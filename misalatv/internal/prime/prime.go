// Package prime identifies Prime Video sessions from the account's watch
// history. Prime Video on a TV or box does not say what is playing (the
// media session only says "PrimeVideo"), but primevideo.com/settings/
// watch-history lists what the account watched, with when. MiSalaTV reads
// it with its own session, taken from a sign-in window (Connect), the same
// way it reads Netflix.
package prime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/chromium"
)

// Apps are the Prime Video app ids on the devices MiSalaTV watches.
var Apps = []string{"com.amazon.amazonvideo.livingroom", "com.amazon.avod.thirdpartyclient", "com.amazon.firebat", "com.amazon.avod", "amazon", "primevideo", "web.primevideo"}

// Saved is the Prime Video session MiSalaTV owns. It lives in a 0600 file
// next to the database and is only ever sent to primevideo.com.
type Saved struct {
	Cookies map[string]string `json:"cookies"`
	// Sites are the cookies of Amazon's own site the sign-in went through
	// (amazon.com.mx, say), by domain. They do not renew a session Amazon
	// ended: the sign-in page it then sends to asks for the password
	// whatever the cookies (max_auth_age=0, seen 2026-12-13).
	Sites   map[string]map[string]string `json:"sites,omitempty"`
	SavedAt time.Time                    `json:"saved_at"`
	// ConnectedAt changes only when you connect again (SavedAt also moves
	// with every renewal), so a running loop knows to start over.
	ConnectedAt time.Time `json:"connected_at"`
	// Profile is the Prime profile the session reads (Prime keeps one
	// history per profile); Profiles are the account's.
	Profile  string   `json:"profile,omitempty"`
	Profiles []string `json:"profiles,omitempty"`
	// Confirmed: you said Profile is the one used on the TV (or the
	// account has only one). Until then the dashboard asks.
	Confirmed bool `json:"profile_confirmed,omitempty"`
	// LastRead is the last request to Amazon, and WaitUntil/Refusals the
	// wait after it refused: kept here so a restart does not ask again
	// right away (a burst of restarts got the session refused and then
	// signed out on 2026-12-02).
	LastRead  time.Time `json:"last_read,omitempty"`
	WaitUntil time.Time `json:"wait_until,omitempty"`
	Refusals  int       `json:"refusals,omitempty"`
	// SignedOutAt is when Amazon signed this session out: a restart does
	// not ask again with it (only connecting again does).
	SignedOutAt time.Time `json:"signed_out_at,omitempty"`
	// RenewSite is the Amazon site Prime sent a renewal to (amazon.com.mx,
	// say): your account's own. A sign-in that went through another one
	// (amazon.com) has no cookies there, and Amazon signed it out at the
	// first renewal (2026-12-10); the phone's sign-in then asks for it too.
	RenewSite string `json:"renew_site,omitempty"`
	// ReopenAfter: no window opens by itself before this, restarts included.
	ReopenAfter time.Time `json:"reopen_after,omitempty"`
}

// HomeSite is the Amazon site of a country's Prime Video accounts, which
// renews their sessions: "MX" is "amazon.com.mx". "" when not known.
func HomeSite(country string) string {
	return map[string]string{
		"MX": "amazon.com.mx", "US": "amazon.com", "CA": "amazon.ca", "BR": "amazon.com.br", "GB": "amazon.co.uk",
		"ES": "amazon.es", "DE": "amazon.de", "AT": "amazon.de", "FR": "amazon.fr", "IT": "amazon.it",
		"JP": "amazon.co.jp", "IN": "amazon.in", "AU": "amazon.com.au",
	}[strings.ToUpper(country)]
}

// SetRenewSite records the Amazon site a renewal went to (Saved.RenewSite).
func SetRenewSite(path, site string) {
	update(path, func(s *Saved) { s.RenewSite = site })
}

// SetSignedOut records that Amazon signed the saved session out.
func SetSignedOut(path string, at time.Time) {
	update(path, func(s *Saved) { s.SignedOutAt = at })
}

// SetReopenAfter records until when no window opens by itself.
func SetReopenAfter(path string, at time.Time) {
	update(path, func(s *Saved) { s.ReopenAfter = at })
}

// SetWait records the wait after Amazon refused (or clears it), for the
// next run too.
func SetWait(path string, until time.Time, refusals int) {
	update(path, func(s *Saved) { s.WaitUntil, s.Refusals = until, refusals })
}

// SessionPath is where the saved session lives, in MiSalaTV's folder.
func SessionPath(dir string) string { return filepath.Join(dir, "prime-session.json") }

// savedMu guards the session file: the reader, the window and the
// dashboard change different parts of it, each by reading it, changing
// its part and writing it back.
var savedMu sync.Mutex

// update changes the saved session at path; an error when there is none.
func update(path string, change func(*Saved)) error {
	savedMu.Lock()
	defer savedMu.Unlock()
	s, err := LoadSaved(path)
	if err != nil {
		return err
	}
	change(s)
	return s.Save(path)
}

// LoadSaved reads the saved session; os.ErrNotExist when there is none.
func LoadSaved(path string) (*Saved, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Saved
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("prime: %s: %w", path, err)
	}
	if !signedInCookies(s.Cookies) {
		return nil, os.ErrNotExist
	}
	return &s, nil
}

// SavedSites are the names of the Amazon sites the saved session covers.
func SavedSites(path string) []string {
	s, err := LoadSaved(path)
	if err != nil {
		return nil
	}
	var out []string
	for site := range s.Sites {
		out = append(out, site)
	}
	sort.Strings(out)
	return out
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

// SignedIn says the cookies are a signed-in Prime Video session.
func SignedIn(c map[string]string) bool { return signedInCookies(c) }

// signedInCookies: primevideo.com sets at-<region>-av once you sign in
// (at-main-av for the worldwide site).
func signedInCookies(c map[string]string) bool {
	for k, v := range c {
		if strings.HasPrefix(k, "at-") && strings.HasSuffix(k, "-av") && v != "" {
			return true
		}
	}
	return false
}

const historyPage = "https://www.primevideo.com/settings/watch-history"

// Connect signs in to Prime Video with MiSalaTV's own browser profile
// (profileDir, kept between connections) and saves the session:
//
//  1. If that profile is still signed in, it connects without a window.
//  2. Otherwise a plain window opens on the watch-history page, which asks
//     you to sign in first. Nothing watches or drives the page: MiSalaTV
//     only looks at cookie names and times, closes the window once you are
//     signed in and reads the session from the browser itself.
//  3. If you close the window first, it reads the session right then.
//
// pick opens the window even when signed in, for choosing the profile
// used on the TV in Prime's own profile menu; it waits for you to close
// the window, and the profile it then reads counts as confirmed. Switching
// profiles is left to you in the window: MiSalaTV switching them itself
// went through Amazon's sign-in each time and got refused (HTTP 503).
func Connect(ctx context.Context, profileDir, sessionPath string, pick bool, status func(string), log func(string, ...any)) error {
	if status == nil {
		status = func(string) {}
	}
	bin, err := chromium.Find()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return err
	}
	handBack(ctx, bin, profileDir, sessionPath)
	old, _ := LoadSaved(sessionPath)
	if !pick && askFirst(old, time.Now()) {
		// Only a history that really opened counts here: a refusal (503) does
		// not tell a live session from one Amazon signed out, and taking it
		// for a connection left a dead one "connected", with no window to
		// sign in (2026-12-13).
		if err := takeSession(ctx, bin, profileDir, sessionPath, false, false, log); err == nil {
			return nil
		}
	}
	start := time.Now()
	win, err := chromium.Open(bin, profileDir, historyPage)
	if err != nil {
		return fmt.Errorf("prime: %w", err)
	}
	closed := make(chan struct{})
	go func() { win.Wait(); close(closed) }()
	var signed <-chan struct{}
	if pick {
		status("In the window, open Prime's profile menu (top right) and choose the profile used on the TV; its watch history shows. Then close the window.")
	} else {
		status("Sign in to Prime Video in the window that opened; it closes by itself (up to half a minute)")
		signed = signedIn(ctx, profileDir, start, closed)
	}
	select {
	case <-closed:
	case <-ctx.Done():
		win.Process.Kill()
		return ctx.Err()
	case <-signed:
		chromium.Close(win, closed)
	}
	status("Signed in. Reading your history, which can take a minute and a half: Amazon refuses two reads in a row")
	// You just signed in: a refusal now only means waiting.
	err = takeSession(ctx, bin, profileDir, sessionPath, pick, pick || sawSignIn(profileDir, start), log)
	if errors.Is(err, ErrRefused) {
		return errors.New("prime: Amazon is refusing requests for now, and no new sign-in was seen; connect again later and sign in in the window")
	}
	if errors.Is(err, errNotSignedIn) {
		return errors.New("prime: the window closed before signing in to Prime Video; try again")
	}
	return err
}

// reopenLimit is how long Reopen leaves its window when Amazon asks to sign
// in: enough to do it if you are there.
const reopenLimit = 3 * time.Minute

// noWindow: a window that ends sooner than this never showed its page.
const noWindow = 2 * time.Second

// showAfter is how long the window stays behind when its history says
// nothing: the page may be one that needs you.
const showAfter = 40 * time.Second

// showWhenAsked brings the window to the front, once, when Amazon's sign-in
// page is where it stopped.
func showWhenAsked(profileDir string, start time.Time, closed <-chan struct{}, show func()) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-closed:
			return
		case <-tick.C:
		}
		page, at, err := chromium.LastVisit(profileDir)
		seen := err == nil && at.After(start)
		if seen && signedInPage(page) {
			return
		}
		if (seen && time.Since(at) > 5*time.Second) || time.Since(start) > showAfter {
			show()
			return
		}
	}
}

// Reopen gets back a session Amazon answered with its sign-in page, by
// itself: the same ordinary window as Connect, with the session as it was
// left, which closes once the history opens. Amazon asks for no password
// there most times, so it opens behind what you are doing (on 2026-12-22, two hours after it ended the session, it
// took 14 seconds). When it does ask, that is yours to do: the window comes
// to the front, waits reopenLimit and closes, and the result is ErrSignedOut.
func Reopen(ctx context.Context, profileDir, sessionPath string, log func(string, ...any)) error {
	bin, err := chromium.Find()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		return err
	}
	if _, err := chromium.ScreenEnv(); err != nil {
		return fmt.Errorf("prime: %w", err) // before touching the profile
	}
	handBack(ctx, bin, profileDir, sessionPath)
	start := time.Now()
	win, show, err := chromium.OpenBehind(bin, profileDir, historyPage)
	if err != nil {
		return fmt.Errorf("prime: %w", err)
	}
	closed := make(chan struct{})
	go func() { win.Wait(); close(closed) }()
	go showWhenAsked(profileDir, start, closed, show)
	limit := time.NewTimer(reopenLimit)
	defer limit.Stop()
	select {
	case <-closed: // you closed it, or it never opened
		if time.Since(start) < noWindow && !sawSignIn(profileDir, start) {
			return fmt.Errorf("prime: %w", chromium.ErrNoWindow)
		}
	case <-signedIn(ctx, profileDir, start, closed):
		chromium.Close(win, closed)
	case <-limit.C:
		chromium.Close(win, closed)
	case <-ctx.Done():
		chromium.Close(win, closed)
		return ctx.Err()
	}
	if !sawSignIn(profileDir, start) {
		return ErrSignedOut // no read with a session that did not open
	}
	return takeSession(ctx, bin, profileDir, sessionPath, false, true, log)
}

// askFirst says whether Connect tries the profile's session before it opens
// a window. Not while Amazon refuses, which asking once more only prolongs,
// and not with a session it ended: that read says nothing new, and the one
// right after the sign-in was refused for coming seconds later (2026-12-25).
func askFirst(old *Saved, now time.Time) bool {
	return old == nil || (!now.Before(old.WaitUntil) && old.SignedOutAt.IsZero())
}

// lastRequest is when MiSalaTV last asked Amazon, with any session, in this
// run (Unix ms).
var lastRequest atomic.Int64

// untilNextRead is how long to wait so a read comes MinGap after the last
// request, this run's or the saved session's.
func untilNextRead(old *Saved, now time.Time) time.Duration {
	last := time.UnixMilli(lastRequest.Load())
	if old != nil && old.LastRead.After(last) {
		last = old.LastRead
	}
	return min(MinGap, max(0, last.Add(MinGap).Sub(now)))
}

var errNotSignedIn = errors.New("prime: not signed in")

// Reconnect takes the session again from MiSalaTV's browser profile without
// opening a window, as Connect does first: after Amazon signed out the
// session MiSalaTV kept, the profile's own often still works. It fails when
// the profile is signed out too; then only Connect (a window) helps.
func Reconnect(ctx context.Context, profileDir, sessionPath string, log func(string, ...any)) error {
	bin, err := chromium.Find()
	if err != nil {
		return err
	}
	if _, err := os.Stat(profileDir); err != nil {
		return err
	}
	// Only a sign-in made in that profile since: otherwise it holds the very
	// session Amazon just ended, and each read with it only adds refusals.
	if old, err := LoadSaved(sessionPath); err == nil && !signedInAfter(profileDir, old.ConnectedAt) {
		return ErrSignedOut
	}
	return takeSession(ctx, bin, profileDir, sessionPath, false, false, log) // a refusal is no proof it works
}

// handBack gives the window's profile the session MiSalaTV kept, when it
// is newer than the profile's own: every read since connecting renewed
// MiSalaTV's tokens, so the profile's are ones Amazon replaced, and a
// window sending them would get the session signed out. A sign-in in the
// window newer than MiSalaTV's session is left alone.
func handBack(ctx context.Context, bin, profileDir, sessionPath string) {
	saved, err := LoadSaved(sessionPath)
	// Also one Amazon answered with its sign-in page: twice on 2026-12-13 the
	// window opened the history with such a session, with no password, while
	// the reads and a windowless browser got the sign-in page.
	if err != nil {
		return
	}
	var newest time.Time
	if times, err := chromium.CookieTimes(profileDir, "primevideo.com"); err == nil {
		for _, t := range times {
			for _, at := range []time.Time{t.Created, t.Updated} {
				if at.After(newest) {
					newest = at
				}
			}
		}
	}
	if !saved.SavedAt.After(newest) {
		return
	}
	chromium.WriteCookies(ctx, bin, profileDir, "primevideo.com", saved.Cookies)
	for site, cs := range saved.Sites { // renewed along with Prime's
		if amazonSite(site) && len(cs) > 0 {
			chromium.WriteCookies(ctx, bin, profileDir, site, cs)
		}
	}
}

// cookieGroup sorts the window's cookies: Prime's own, and those of each
// Amazon site the sign-in went through (Saved.Sites).
func cookieGroup(domain string) string {
	if domain == "primevideo.com" || strings.HasSuffix(domain, ".primevideo.com") {
		return "primevideo.com"
	}
	return AmazonSite(domain)
}

// takeSession reads the profile's session and keeps it if the watch
// history opens with it. trusted is for one you just signed in to: it is
// kept too when Amazon refuses the read (HTTP 503) for now.
func takeSession(ctx context.Context, bin, profileDir, sessionPath string, picked, trusted bool, log func(string, ...any)) error {
	// Prime's cookies and those of the Amazon sites the sign-in went
	// through: without these the first renewal, an hour later, lands on the
	// sign-in page (every session taken from the window until 2026-12-13).
	all, err := chromium.ReadGroups(ctx, bin, profileDir, cookieGroup)
	if err != nil {
		return err
	}
	cookies := all["primevideo.com"]
	if !signedInCookies(cookies) {
		return errNotSignedIn
	}
	delete(all, "primevideo.com")
	for site, cs := range all {
		if !siteSignedIn(cs) {
			delete(all, site) // passed through, not signed in there
		}
	}
	c := &Client{Cookies: func() (map[string]string, error) { return cookies, nil }, Sites: all, Log: log}
	old, _ := LoadSaved(sessionPath)
	if trusted { // just signed in: a minute more now, not ten after a refusal
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(untilNextRead(old, time.Now())):
		}
	}
	_, err = c.History(ctx)
	refused := errors.Is(err, ErrRefused)
	if err != nil && !keepSigned(err, trusted) {
		return err
	}
	now, sites := c.current(cookies), c.siteCookies()
	savedMu.Lock()
	old, _ = LoadSaved(sessionPath) // again: the reader may have written since
	saved := newSaved(now, c, old, picked, time.Now())
	saved.Sites = sites
	if refused { // the loop waits too, as after a refusal of its own
		saved.WaitUntil, saved.Refusals = time.Now().Add(RefusedWait), 1
	}
	err = saved.Save(sessionPath)
	savedMu.Unlock()
	if err != nil {
		return err
	}
	if !refused {
		handOver(sessionPath, c)
	}
	return nil
}

// keepSigned says whether a session whose first read failed is kept: only
// one just signed in to, when Amazon refused (the loop asks again later).
func keepSigned(err error, trusted bool) bool { return trusted && errors.Is(err, ErrRefused) }

// connectRead is the history a connect just read, by session file, for the
// loop to match at once. Asking Amazon for it again a minute and a half
// later was refused (2026-12-13), and the match waited ten minutes more.
var (
	connectMu   sync.Mutex
	connectRead = map[string]pageAt{}
)

type pageAt struct {
	page *page
	at   time.Time
}

func handOver(sessionPath string, from *Client) {
	from.mu.Lock()
	p := pageAt{from.last, from.lastAt}
	from.mu.Unlock()
	if p.page == nil {
		return
	}
	connectMu.Lock()
	connectRead[sessionPath] = p
	connectMu.Unlock()
}

// ConnectRead is the history a connect read moments ago, once: for the
// loop that matches it (the dashboard's checks leave it alone).
func (c *Client) ConnectRead() ([]Viewed, bool) {
	connectMu.Lock()
	p, ok := connectRead[c.SessionPath]
	delete(connectRead, c.SessionPath)
	connectMu.Unlock()
	if !ok || time.Since(p.at) > 5*time.Minute {
		return nil, false
	}
	c.mu.Lock()
	c.last, c.lastAt = p.page, p.at
	c.mu.Unlock()
	return p.page.history, true
}

// RefusedWait is how long to leave Amazon alone after its first refusal.
const RefusedWait = 10 * time.Minute

// siteSignedIn says whether an Amazon site's cookies are a sign-in there:
// at-main, or at-acb<country>.
func siteSignedIn(cs map[string]string) bool {
	for k, v := range cs {
		if strings.HasPrefix(k, "at-") && v != "" {
			return true
		}
	}
	return false
}

// current is cookies with what Amazon renewed or deleted in this client's
// answers: the tokens it replaced must never be saved (it signs a session
// out when an old one comes back).
func (c *Client) current(cookies map[string]string) map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]string, len(cookies))
	for k, v := range cookies {
		out[k] = v
	}
	for k, v := range c.fresh {
		out[k] = v
	}
	for k := range c.gone {
		delete(out, k)
	}
	return out
}

// newSaved is the session to keep: the profile it reads, and whether that
// profile is confirmed as the TV's: you just chose it in the window, the
// account has only one, or it is the one you confirmed before.
func newSaved(cookies map[string]string, c *Client, old *Saved, picked bool, now time.Time) *Saved {
	// LastRead: the check just read the history, so the loop waits MinGap.
	saved := &Saved{Cookies: cookies, SavedAt: now, ConnectedAt: now, LastRead: now}
	if active, profiles, _, ok := c.Last(); ok {
		saved.Profile, saved.Profiles = active, profiles
	} else if old != nil { // Amazon refused: keep what it last said
		saved.Profile, saved.Profiles = old.Profile, old.Profiles
	}
	if old != nil {
		saved.RenewSite = old.RenewSite
	}
	saved.Confirmed = picked || (len(saved.Profiles) <= 1 && saved.Profile != "") ||
		(old != nil && old.Confirmed && old.Profile == saved.Profile)
	return saved
}

// AmazonSite is the domain of an Amazon sign-in host, for Saved.Sites:
// "www.amazon.com.mx" is "amazon.com.mx". "" for any other host.
func AmazonSite(host string) string {
	h := strings.TrimPrefix(strings.ToLower(host), "www.")
	if !amazonSite(h) {
		return ""
	}
	return h
}

// amazonSiteRe is an Amazon shop's domain: amazon.com, amazon.de,
// amazon.co.uk, amazon.com.mx; not amazon.anything.else.
var amazonSiteRe = regexp.MustCompile(`^amazon\.(com|[a-z]{2}|(com|co)\.[a-z]{2})$`)

func amazonSite(d string) bool { return amazonSiteRe.MatchString(d) }

// signInCookie is a cookie Amazon sets when signing in: at-*-av, or
// x-main*-av. Chrome keeps a cookie's creation time when it is overwritten,
// so on 2026-12-03 a sign-in renewed at-main-av without a new creation time
// and only x-main-av showed it.
// signedInPage says whether a page the window shows means it is signed in:
// a Prime Video page, not Amazon's sign-in or its checks on the way.
func signedInPage(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !(u.Host == "primevideo.com" || strings.HasSuffix(u.Host, ".primevideo.com")) {
		return false
	}
	p := strings.ToLower(u.Path)
	return !strings.Contains(p, "/ap/") && !strings.Contains(p, "signin") && !strings.Contains(p, "/auth/")
}

func signInCookie(name string) bool {
	return strings.HasSuffix(name, "-av") && (strings.HasPrefix(name, "at-") || strings.HasPrefix(name, "x-main"))
}

// signedIn closes the channel once the window is signed in: it shows a
// Prime Video page that is not Amazon's sign-in (the window opens on the
// watch history, which sends you to sign in first when you are not), or
// the cookie store shows a sign-in made after start. The first covers a
// window that is signed in from the start (the session MiSalaTV handed
// back still worked for it, and there was no sign-in to see: it stayed
// open on 2026-12-03); the second, a sign-in whose page has not reached
// the history file yet. Chrome writes both to disk with a lag of seconds,
// and keeps a cookie's Created when a sign-in overwrites it, so Updated
// counts too.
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
			if sawSignIn(profileDir, start) {
				close(done)
				return
			}
		}
	}()
	return done
}

// sawSignIn says whether the window signed in after start (see signedIn).
func sawSignIn(profileDir string, start time.Time) bool {
	if url, at, err := chromium.LastVisit(profileDir); err == nil && at.After(start) && signedInPage(url) {
		return true
	}
	return signedInAfter(profileDir, start)
}

// signedInAfter says whether the profile's cookies show a sign-in after start.
func signedInAfter(profileDir string, start time.Time) bool {
	c, err := chromium.CookieTimes(profileDir, "primevideo.com")
	if err != nil {
		return false
	}
	for name, t := range c {
		if signInCookie(name) && (t.Created.After(start) || t.Updated.After(start)) {
			return true
		}
	}
	return false
}

// Client reads the account's watch history with a session.
type Client struct {
	Cookies func() (map[string]string, error)
	// Sites are the Amazon sites' cookies when there is no SessionPath to
	// read them from (a session being taken from the window).
	Sites       map[string]map[string]string
	SessionPath string // updated with the cookies Amazon renews, so the session lasts
	BaseURL     string // "" = https://www.primevideo.com (tests override)
	HTTP        *http.Client
	// Log, when set, gets one line per request to Amazon: the answer, the
	// pages it went through and the names of the cookies it renewed or
	// deleted (never their values), to see why a session gets signed out.
	Log func(msg string, args ...any)

	mu    sync.Mutex
	jar   http.CookieJar
	fresh map[string]string // every cookie Amazon set, on any of its hosts
	sites map[string]bool   // the Amazon sites (Saved.Sites) the jar holds
	gone  map[string]bool   // cookies Amazon deleted
	// seen is the saved session's SavedAt the jar matches: when someone
	// else saves it (connecting again), the jar is built again from it
	// rather than going on with tokens Amazon has replaced.
	seen time.Time
	// what the last page said, so the dashboard need not ask Amazon
	last   *page
	lastAt time.Time
	// inflight are the requests to Amazon under way: MiSalaTV waits for
	// them before it stops (see fetch).
	inflight sync.WaitGroup
	// One request at a time, and one paced read at a time: each answer
	// renews the session's tokens, and requests sent together with the
	// same tokens are a reuse Amazon answers with 503s and then a sign-out
	// (three at once on 2026-12-10, from the identify loop, the phone app
	// and the dashboard asking together).
	reqMu, paceMu sync.Mutex
}

// Wait returns when no request to Amazon is under way.
func (c *Client) Wait() { c.inflight.Wait() }

// MinGap is the least time between two reads of the history page: back-to-
// back requests (the dashboard's status right after the loop's read) were
// what Amazon answered with 503.
const MinGap = 90 * time.Second

// ErrTooSoon means the page was read less than MinGap ago; Last has it.
var ErrTooSoon = errors.New("prime: read moments ago")

// Last is what the last read of the page said: the profile it was read
// with and the account's profiles. ok is false before the first read.
func (c *Client) Last() (active string, profiles []string, at time.Time, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		return "", nil, time.Time{}, false
	}
	for _, p := range c.last.profiles {
		profiles = append(profiles, p.Name)
		if p.Active {
			active = p.Name
		}
	}
	return active, profiles, c.lastAt, true
}

// recordingJar is a cookie jar that also notes every cookie set on a
// primevideo.com host. The profile switch goes through na.primevideo.com,
// which issues the new tokens; a jar read back only for www would miss
// them and save tokens Amazon has already replaced (signed out an hour
// later).
type recordingJar struct {
	http.CookieJar
	c *Client
}

func (j recordingJar) SetCookies(u *url.URL, cs []*http.Cookie) {
	j.CookieJar.SetCookies(u, cs)
	if b, _ := url.Parse(j.c.base()); !strings.HasSuffix(u.Hostname(), "primevideo.com") && u.Hostname() != b.Hostname() {
		return // an Amazon site's renewals stay in the jar (keepSession reads them there)
	}
	j.c.mu.Lock()
	defer j.c.mu.Unlock()
	if j.c.fresh == nil {
		j.c.fresh = map[string]string{}
	}
	if j.c.gone == nil {
		j.c.gone = map[string]bool{}
	}
	for _, k := range cs {
		deleted := k.Value == "" || k.Value == `""` || k.MaxAge < 0 || (!k.Expires.IsZero() && k.Expires.Before(time.Now()))
		if deleted {
			delete(j.c.fresh, k.Name)
			j.c.gone[k.Name] = true
		} else {
			j.c.fresh[k.Name] = rawValue(k)
			delete(j.c.gone, k.Name)
		}
	}
}

// Some of Amazon's cookies (x-main-av, x-acbmx) have their value in double
// quotes, and a browser sends them so. Go keeps the quotes apart
// (Cookie.Quoted) and drops any left in Value, so a session read from the
// browser went out with those cookies changed.

// siteCookie is a cookie as a browser stored it, its quotes kept.
func siteCookie(name, value, domain string) *http.Cookie {
	k := &http.Cookie{Name: name, Value: value, Domain: domain, Path: "/"}
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		k.Value, k.Quoted = value[1:len(value)-1], true
	}
	return k
}

// rawValue is the value as a browser stores it, with its quotes.
func rawValue(k *http.Cookie) string {
	if k.Quoted {
		return `"` + k.Value + `"`
	}
	return k.Value
}

// SessionCookies reads the cookies of the saved session.
func SessionCookies(path string) func() (map[string]string, error) {
	return func() (map[string]string, error) {
		s, err := LoadSaved(path)
		if err != nil {
			return nil, ErrNotConnected
		}
		return s.Cookies, nil
	}
}

// ErrNotConnected means there is no saved Prime Video session.
var ErrNotConnected = errors.New("prime: Prime Video is not connected")

// ErrSignedOut means Amazon no longer takes the saved session.
var ErrSignedOut = errors.New("prime: the saved Prime Video session no longer works: connect again")

// ErrRefused means Amazon turned the request away (too many, or it took it
// for a robot): wait a good while before asking again.
var ErrRefused = errors.New("prime: Amazon refused the request for now")

// Viewed is one title of the watch history: a movie, or one episode.
type Viewed struct {
	Profile      string    // the Prime profile that watched it
	ID           string    // the title's GTI (amzn1.dv.gti...)
	Title        string    // the movie (with its year), or the season ("Show - Season 3")
	Kind         string    // movie | season | episode | ... as Prime says
	EpisodeID    string    // the episode's GTI; "" for a movie
	EpisodeTitle string    // as Prime shows it: "Episode 6: SIX"
	Time         time.Time // when it was watched
}

// Profile is a Prime Video profile of the account.
type Profile struct {
	ID, Name string
	Active   bool
}

// page is what the watch-history page says.
type page struct {
	history  []Viewed
	profiles []Profile
}

// History reads the latest page of the watch history of the session's
// profile, newest first. It never switches profiles: every switch goes
// through Amazon's sign-in and replaces the session's tokens, and doing it
// every couple of minutes got the session signed out and the page refused
// (HTTP 503). You pick the profile in MiSalaTV's window (Connect, pick).
func (c *Client) History(ctx context.Context) ([]Viewed, error) {
	pg, err := c.page(ctx)
	if err != nil {
		return nil, err
	}
	return pg.history, nil
}

// Confirm records that the profile the session reads is the one used on
// the TV. No request to Amazon.
func Confirm(path string) error {
	return update(path, func(s *Saved) { s.Confirmed = true })
}

// Active is the profile the session reads now.
func (c *Client) Active(ctx context.Context) (string, []Profile, error) {
	pg, err := c.page(ctx)
	if err != nil {
		return "", nil, err
	}
	for _, p := range pg.profiles {
		if p.Active {
			return p.Name, pg.profiles, nil
		}
	}
	return "", pg.profiles, nil
}

// Profiles lists the account's profiles.
func (c *Client) Profiles(ctx context.Context) ([]Profile, error) {
	pg, err := c.page(ctx)
	if err != nil {
		return nil, err
	}
	return pg.profiles, nil
}

// Page returns the raw watch-history page (for troubleshooting).
func (c *Client) Page(ctx context.Context) ([]byte, error) {
	return c.get(ctx, "/settings/watch-history")
}

func (c *Client) page(ctx context.Context) (*page, error) {
	b, err := c.get(ctx, "/settings/watch-history")
	if err != nil {
		return nil, err
	}
	pg, err := parsePage(b)
	if err == nil {
		c.mu.Lock()
		c.last, c.lastAt = pg, time.Now()
		c.mu.Unlock()
	}
	return pg, err
}

// HistoryPaced reads the history unless it was read less than MinGap ago
// (ErrTooSoon): for loops and checks that should never ask twice in a row.
func (c *Client) HistoryPaced(ctx context.Context) ([]Viewed, error) {
	c.paceMu.Lock() // a second caller waits, then finds the page just read
	defer c.paceMu.Unlock()
	c.mu.Lock()
	soon := c.last != nil && time.Since(c.lastAt) < MinGap
	c.mu.Unlock()
	if sv, err := LoadSaved(c.SessionPath); c.SessionPath != "" && err == nil && time.Since(sv.LastRead) < MinGap {
		soon = true // another run (before a restart) asked just now
	}
	if soon {
		return nil, ErrTooSoon
	}
	return c.History(ctx)
}

// active says whether name is the profile the page was read with.
func (pg *page) active(name string) bool {
	for _, p := range pg.profiles {
		if p.Active {
			return p.Name == name
		}
	}
	return false
}

func (c *Client) base() string {
	if b := strings.TrimRight(c.BaseURL, "/"); b != "" {
		return b
	}
	return "https://www.primevideo.com"
}

// cookieJar holds the session while MiSalaTV runs, seeded from Cookies;
// the cookies Amazon sets (renewals, the profile switch) land in it.
func (c *Client) cookieJar() (http.CookieJar, error) {
	c.mu.Lock()
	defer c.mu.Unlock() // seeding uses the plain jar, so this lock is not taken again
	var savedAt time.Time
	if c.SessionPath != "" {
		if sv, err := LoadSaved(c.SessionPath); err == nil {
			savedAt = sv.SavedAt
		}
	}
	if c.jar != nil && savedAt.Equal(c.seen) {
		return c.jar, nil
	}
	c.jar, c.fresh, c.gone, c.seen = nil, nil, nil, savedAt
	if c.Cookies == nil {
		return nil, ErrNotConnected
	}
	cookies, err := c.Cookies()
	if err != nil {
		return nil, err
	}
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(c.base())
	list := make([]*http.Cookie, 0, len(cookies))
	for k, v := range cookies {
		list = append(list, siteCookie(k, v, u.Hostname()))
	}
	if strings.HasPrefix(u.Hostname(), "www.") {
		for _, k := range list {
			k.Domain = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	jar.SetCookies(u, list)
	c.sites = map[string]bool{}
	sites := c.Sites
	if c.SessionPath != "" {
		if sv, err := LoadSaved(c.SessionPath); err == nil {
			sites = sv.Sites
		}
	}
	for site, cs := range sites {
		su, err := url.Parse("https://www." + site + "/")
		if err != nil || !amazonSite(site) {
			continue
		}
		var l []*http.Cookie
		for k, v := range cs {
			l = append(l, siteCookie(k, v, site))
		}
		jar.SetCookies(su, l)
		c.sites[site] = true
	}
	c.jar = recordingJar{jar, c}
	return c.jar, nil
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	return c.fetch(ctx, path, true)
}

// fetch GETs path with the session. follow=false is for the profile
// switch: it goes through Amazon's sign-in hops (pickactor, auth/return),
// which set the new profile's cookies, and stops before the store front it
// ends on (a heavy page Amazon sometimes refuses to scripts), taking that
// last redirect as success.
func (c *Client) fetch(ctx context.Context, path string, follow bool) ([]byte, error) {
	c.reqMu.Lock() // the jar too: one taken after the last answer's renewals
	defer c.reqMu.Unlock()
	jar, err := c.cookieJar()
	if err != nil {
		return nil, err
	}
	// A request once sent is never cut off, not even when MiSalaTV stops:
	// Amazon may renew the session's tokens in its answer, and a stop that
	// dropped the answer would leave the saved session with tokens Amazon
	// has replaced; using them signs the session out (it did, after a burst
	// of restarts, on 2026-12-02 and 2026-12-03). The client's timeout
	// still bounds it, and MiSalaTV waits for it (Wait) before it exits.
	c.inflight.Add(1)
	defer c.inflight.Done()
	ctx = context.WithoutCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, "GET", c.base()+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	hc := &http.Client{Timeout: 25 * time.Second, Jar: jar}
	if c.HTTP != nil {
		hc.Transport, hc.Timeout = c.HTTP.Transport, c.HTTP.Timeout
	}
	if !follow {
		hc.CheckRedirect = func(r *http.Request, via []*http.Request) error {
			if len(via) >= 10 || strings.Contains(r.URL.Path, "/storefront") {
				return http.ErrUseLastResponse
			}
			return nil
		}
	}
	var hops []string
	prev := hc.CheckRedirect
	hc.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		hops = append(hops, r.URL.Host+r.URL.Path)
		if prev != nil {
			return prev(r, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	sentNames := c.cookieNames(jar)
	lastRequest.Store(time.Now().UnixMilli())
	resp, err := hc.Do(req)
	// a hop through Amazon's own site is a renewal there: remember which
	// site, for the next sign-in to cover it (Saved.RenewSite)
	for _, h := range hops {
		if site := AmazonSite(strings.SplitN(h, "/", 2)[0]); site != "" && c.SessionPath != "" {
			SetRenewSite(c.SessionPath, site)
			if !c.sites[site] && c.Log != nil {
				c.Log("Prime Video renews through a site the session has no cookies of", "site", site)
			}
		}
	}
	// Whatever Amazon answered, the tokens it renewed (or deleted) are saved
	// right away, before the body is read: going on after a restart with
	// ones it replaced signs the session out.
	renewed, deleted := c.changedNames()
	c.keepSession()
	if c.Log != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		c.Log("Prime Video request", "path", strings.SplitN(path, "?", 2)[0], "status", status, "hops", strings.Join(hops, " > "),
			"sent", sentNames, "renewed", renewed, "deleted", deleted, "err", err)
	}
	if err != nil {
		return nil, fmt.Errorf("prime: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if !follow && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, nil
	}
	if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrRefused, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prime: HTTP %d on %s", resp.StatusCode, strings.SplitN(path, "?", 2)[0])
	}
	if strings.Contains(resp.Request.URL.Path, "/ap/signin") {
		if c.Log != nil {
			c.Log("Prime Video: Amazon's sign-in page", "asks", signInAsks(resp.Request.URL, b))
		}
		return nil, ErrSignedOut
	}
	return b, nil
}

var (
	reInput  = regexp.MustCompile(`(?i)<input\b[^>]*>`)
	reName   = regexp.MustCompile(`(?i)\bname="([\w.-]{1,40})"`)
	reDigits = regexp.MustCompile(`^\d{1,9}$`)
)

// signInAsks says what a sign-in page wants, to tell a full sign-in from a
// pass-through: how old a sign-in it accepts, and its form's field names.
// Never a value: the address and the form carry tokens.
func signInAsks(u *url.URL, body []byte) string {
	var out []string
	if v := u.Query().Get("openid.pape.max_auth_age"); reDigits.MatchString(v) {
		out = append(out, "max_auth_age="+v)
	}
	for _, in := range reInput.FindAll(body, 60) {
		if m := reName.FindSubmatch(in); m != nil && !slices.Contains(out, string(m[1])) {
			out = append(out, string(m[1]))
		}
	}
	return strings.Join(out, " ")
}

// cookieNames is how many cookies the jar sends to the site, and the names
// of the session's tokens among them (never values).
func (c *Client) cookieNames(jar http.CookieJar) string {
	u, err := url.Parse(c.base())
	if err != nil {
		return ""
	}
	var names []string
	n := 0
	for _, k := range jar.Cookies(u) {
		n++
		if strings.HasPrefix(k.Name, "at-") || strings.HasPrefix(k.Name, "sess-") || strings.HasPrefix(k.Name, "x-") || k.Name == "session-token" || k.Name == "session-id" {
			names = append(names, k.Name)
		}
	}
	sort.Strings(names)
	return fmt.Sprintf("%d (%s)", n, strings.Join(names, " "))
}

// changedNames are the names of the cookies Amazon set or deleted since
// the jar was made (never values).
func (c *Client) changedNames() (renewed, deleted string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var r, d []string
	for k := range c.fresh {
		r = append(r, k)
	}
	for k := range c.gone {
		d = append(d, k)
	}
	sort.Strings(r)
	sort.Strings(d)
	return strings.Join(r, " "), strings.Join(d, " ")
}

// keepSession writes the cookies Amazon set back to the saved session, so
// renewals (and a profile switch's new tokens) last past a restart.
func (c *Client) keepSession() {
	if c.SessionPath == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	savedMu.Lock()
	defer savedMu.Unlock()
	s, err := LoadSaved(c.SessionPath)
	if err != nil {
		return
	}
	// What the jar now sends to the site wins over the raw list of what was
	// set: one answer can renew a token on the site's domain and delete the
	// same name on the host alone, and saving that delete lost the renewal
	// (the session worked until a restart, then Amazon signed it out).
	live := map[string][]string{}
	if c.jar != nil {
		if u, err := url.Parse(c.base()); err == nil {
			for _, k := range c.jar.Cookies(u) {
				live[k.Name] = append(live[k.Name], rawValue(k))
			}
		}
	}
	for name, v := range c.fresh {
		s.Cookies[name] = v
	}
	for name := range c.gone {
		vs, ok := live[name]
		if !ok {
			delete(s.Cookies, name)
			continue
		}
		if f, set := c.fresh[name]; !set || !slices.Contains(vs, f) {
			s.Cookies[name] = vs[len(vs)-1]
		}
	}
	if !signedInCookies(s.Cookies) {
		return // Amazon took the sign-in away: keep what there was, to show it
	}
	for site, cs := range c.jarSites() {
		if s.Sites == nil {
			s.Sites = map[string]map[string]string{}
		}
		s.Sites[site] = cs
	}
	s.LastRead = time.Now() // called once per request
	s.SavedAt = s.LastRead
	if s.Save(c.SessionPath) == nil {
		c.seen = s.SavedAt
	}
}

// siteCookies are the Amazon sites' cookies as the jar now holds them.
func (c *Client) siteCookies() map[string]map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jarSites()
}

// jarSites reads the Amazon sites' cookies from the jar (renewed on the hop
// through the site; one it deleted is gone). Call it with c.mu held.
func (c *Client) jarSites() map[string]map[string]string {
	if c.jar == nil {
		return nil
	}
	out := map[string]map[string]string{}
	for site := range c.sites {
		su, err := url.Parse("https://www." + site + "/")
		if err != nil {
			continue
		}
		cs := map[string]string{}
		for _, k := range c.jar.Cookies(su) {
			cs[k.Name] = rawValue(k) // a host cookie set on the hop comes after the seeded domain one
		}
		if len(cs) > 0 {
			out[site] = cs
		}
	}
	return out
}

var reData = regexp.MustCompile(`(?s)<script[^>]*type="(?:application/json|text/template)"[^>]*>(.*?)</script>`)

// ErrNoHistory means the page did not carry a watch history: Amazon
// changed it, or it is a sign-in page.
var ErrNoHistory = errors.New("prime: the watch-history page has no history in it")

// parsePage reads the JSON the page carries: a widget of type
// watch-history with date sections, each with the titles watched that day
// (a season lists its episodes as children), and the account's profiles.
func parsePage(b []byte) (*page, error) {
	pg := &page{}
	found := false
	var active string
	for _, m := range reData.FindAllSubmatch(b, -1) {
		var doc any
		if json.Unmarshal(m[1], &doc) != nil {
			continue
		}
		if pg.profiles == nil {
			pg.profiles = findProfiles(doc)
		}
		w := findWidget(doc)
		if w == nil || found {
			continue
		}
		found = true
		for _, sec := range sections(w) {
			for _, t := range list(sec["titles"]) {
				noteFields("title", t)
				for _, e := range list(t["children"]) {
					noteFields("episode", e)
				}
				item := Viewed{ID: str(t["gti"]), Title: text(t["title"]), Kind: str(t["titleType"]), Time: ms(t["time"])}
				kids := list(t["children"])
				if len(kids) == 0 {
					pg.history = append(pg.history, item)
					continue
				}
				for _, e := range kids {
					ep := item
					ep.Kind, ep.EpisodeID, ep.EpisodeTitle = str(e["titleType"]), str(e["gti"]), text(e["title"])
					if t := ms(e["time"]); !t.IsZero() {
						ep.Time = t
					}
					pg.history = append(pg.history, ep)
				}
			}
		}
	}
	if !found {
		return nil, ErrNoHistory
	}
	for _, p := range pg.profiles {
		if p.Active {
			active = p.Name
		}
	}
	for i := range pg.history {
		pg.history[i].Profile = active
	}
	return pg, nil
}

// Fields are the names (never the values) of the fields a history entry
// had in the last read: to see whether Amazon says how far you got.
var (
	fieldsMu sync.Mutex
	fields   = map[string]bool{}
)

func noteFields(kind string, m map[string]any) {
	fieldsMu.Lock()
	defer fieldsMu.Unlock()
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			for k2 := range sub {
				fields[kind+"."+k+"."+k2] = true
			}
		}
		fields[kind+"."+k] = true
	}
}

// Fields lists the field names seen in history entries.
func Fields() []string {
	fieldsMu.Lock()
	defer fieldsMu.Unlock()
	out := make([]string, 0, len(fields))
	for k := range fields {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// findProfiles reads activeProfile and otherProfiles from the navigation bar.
func findProfiles(v any) []Profile {
	switch x := v.(type) {
	case map[string]any:
		if a, ok := x["activeProfile"].(map[string]any); ok {
			out := []Profile{{ID: str(a["id"]), Name: str(a["name"]), Active: true}}
			for _, o := range list(x["otherProfiles"]) {
				out = append(out, Profile{ID: str(o["id"]), Name: str(o["name"])})
			}
			return out
		}
		for _, c := range x {
			if p := findProfiles(c); p != nil {
				return p
			}
		}
	case []any:
		for _, c := range x {
			if p := findProfiles(c); p != nil {
				return p
			}
		}
	}
	return nil
}

// findWidget walks the JSON for the object with widgetType watch-history.
func findWidget(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if x["widgetType"] == "watch-history" {
			return x
		}
		for _, c := range x {
			if w := findWidget(c); w != nil {
				return w
			}
		}
	case []any:
		for _, c := range x {
			if w := findWidget(c); w != nil {
				return w
			}
		}
	}
	return nil
}

// sections finds the date sections under the widget: content.content.titles.
func sections(w map[string]any) []map[string]any {
	c, _ := w["content"].(map[string]any)
	if cc, ok := c["content"].(map[string]any); ok {
		c = cc
	}
	return list(c["titles"])
}

func list(v any) []map[string]any {
	a, _ := v.([]any)
	out := make([]map[string]any, 0, len(a))
	for _, e := range a {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func str(v any) string { s, _ := v.(string); return s }

func text(v any) string {
	if m, ok := v.(map[string]any); ok {
		return html.UnescapeString(str(m["text"]))
	}
	return html.UnescapeString(str(v))
}

func ms(v any) time.Time {
	if f, ok := v.(float64); ok && f > 0 {
		return time.UnixMilli(int64(f))
	}
	return time.Time{}
}

// NextRead is the earliest time HistoryPaced will ask Amazon again: MinGap
// after the last read by this client or by a connect (saved LastRead).
func (c *Client) NextRead() time.Time {
	connectMu.Lock()
	_, ready := connectRead[c.SessionPath]
	connectMu.Unlock()
	if ready { // a connect's read waits: no request needed
		return time.Time{}
	}
	c.mu.Lock()
	last := c.lastAt
	if c.last == nil {
		last = time.Time{}
	}
	c.mu.Unlock()
	if sv, err := LoadSaved(c.SessionPath); c.SessionPath != "" && err == nil && sv.LastRead.After(last) {
		last = sv.LastRead
	}
	if last.IsZero() {
		return time.Time{}
	}
	return last.Add(MinGap)
}
