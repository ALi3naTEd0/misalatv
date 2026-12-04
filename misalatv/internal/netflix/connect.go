package netflix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/chromium"
)

// Saved is the Netflix session MiSalaTV owns, taken from its own browser
// window ("Connect Netflix"). It lives in a 0600 file next to the
// database and is only ever sent to Netflix.
type Saved struct {
	Cookies map[string]string `json:"cookies"`
	SavedAt time.Time         `json:"saved_at"`
	How     string            `json:"how"` // connect
}

// SessionPath is where the saved session lives, in MiSalaTV's folder.
func SessionPath(dir string) string { return filepath.Join(dir, "netflix-session.json") }

// LoadSaved reads a saved session; os.ErrNotExist when there is none.
func LoadSaved(path string) (*Saved, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Saved
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("netflix: %s: %w", path, err)
	}
	if s.Cookies["NetflixId"] == "" {
		return nil, os.ErrNotExist
	}
	return &s, nil
}

// Save writes the session atomically, readable only by you.
func (s *Saved) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SessionCookies is the cookie source MiSalaTV uses: its own saved session
// first, else a readable browser on this machine.
func SessionCookies(path string) func() (map[string]string, string, error) {
	return func() (map[string]string, string, error) {
		if s, err := LoadSaved(path); err == nil {
			return s.Cookies, "misalatv (" + s.How + ")", nil
		}
		return BrowserCookies()
	}
}

// Connect signs in to Netflix with MiSalaTV's own browser profile
// (profileDir, kept between connections) and saves the session to
// sessionPath, asking as little as possible of you:
//
//  1. If that profile is still signed in, it connects without a window.
//  2. Otherwise a plain window opens on Netflix's sign-in page, with nothing
//     watching or driving the page. Chrome keeps cookie names unencrypted
//     on disk, so MiSalaTV sees when the sign-in and the profile choice
//     have happened, closes the window itself and reads the session.
//  3. If you close the window first, it reads the session right then.
//
// The session is read by opening the same profile again with no window
// and no page and asking the browser itself, which is what can decrypt
// its cookies on every system. status, if set, is told what is happening.
func Connect(ctx context.Context, profileDir, sessionPath string, status func(string)) (*Profile, error) {
	if status == nil {
		status = func(string) {}
	}
	bin, err := chromium.Find()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return nil, err
	}
	if p, err := takeSession(ctx, bin, profileDir, sessionPath); err == nil {
		status("Connected as " + p.Name)
		return p, nil
	}
	page, ask := "https://www.netflix.com/login",
		"Sign in to Netflix in the window that opened and pick your profile; it closes by itself (up to half a minute)"
	for round := 0; round < 2; round++ {
		start := time.Now()
		win, err := chromium.Open(bin, profileDir, page)
		if err != nil {
			return nil, fmt.Errorf("netflix: %w", err)
		}
		closed := make(chan struct{})
		go func() { win.Wait(); close(closed) }()
		status(ask)
		select {
		case <-closed:
		case <-ctx.Done():
			win.Process.Kill()
			return nil, ctx.Err()
		case <-signedIn(ctx, profileDir, start, closed):
			chromium.Close(win, closed)
		}
		status("Reading the session…")
		p, err := takeSession(ctx, bin, profileDir, sessionPath)
		switch {
		case err == nil:
			status("Connected as " + p.Name)
			return p, nil
		case errors.Is(err, errNotSignedIn):
			return nil, errors.New("netflix: the window closed before signing in to Netflix; try again")
		}
		// Signed in, no profile yet: once more, on the profile picker.
		page, ask = "https://www.netflix.com/browse", "Pick your Netflix profile in the window; it closes by itself"
	}
	return nil, errors.New("netflix: signed in, but Netflix did not open a profile; try again and pick one")
}

var errNotSignedIn = errors.New("netflix: not signed in")

// takeSession reads the profile's session and keeps it if Netflix opens a
// profile with it.
func takeSession(ctx context.Context, bin, profileDir, sessionPath string) (*Profile, error) {
	cookies, err := chromium.ReadCookies(ctx, bin, profileDir, "netflix.com")
	if err != nil {
		return nil, err
	}
	if cookies["NetflixId"] == "" {
		return nil, errNotSignedIn
	}
	c := &Client{Cookies: func() (map[string]string, string, error) { return cookies, "connect", nil }}
	p, err := c.Profile(ctx)
	if err != nil {
		return nil, err
	}
	if err := (&Saved{Cookies: cookies, SavedAt: time.Now(), How: "connect"}).Save(sessionPath); err != nil {
		return nil, err
	}
	return p, nil
}

// signedIn reports (by closing the channel) when the profile's cookie
// store shows a sign-in made after start and the profile choice that
// follows it: Netflix sets NetflixId when you sign in and profilesNewSession
// right after, at the profile choice. Only cookie names and times are read,
// which Chrome keeps unencrypted; nothing touches the page. Where the store
// cannot be read (Windows keeps it locked), it never fires, and closing the
// window is what continues.
func signedIn(ctx context.Context, profileDir string, start time.Time, stop <-chan struct{}) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(1500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-tick.C:
			}
			c, err := chromium.CookieTimes(profileDir, "netflix.com")
			if err != nil {
				continue
			}
			id, ok := c["NetflixId"]
			ps, ok2 := c["profilesNewSession"]
			if ok && ok2 && (id.Created.After(start) || ps.Created.After(start)) && !ps.Accessed.Before(id.Created) {
				// Chrome writes cookies to disk in batches (about every 30 s),
				// so by the time they show the profile choice is long done.
				close(done)
				return
			}
		}
	}()
	return done
}
