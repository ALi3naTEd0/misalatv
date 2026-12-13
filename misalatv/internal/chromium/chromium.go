// Package chromium opens a sign-in window in a Chromium-family browser
// with MiSalaTV's own profile and reads that profile's session back, for
// services that only say what you watched to a signed-in account (Netflix,
// Prime Video). Your password never reaches MiSalaTV: you type it in the
// browser, and only the resulting cookies are kept.
package chromium

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	_ "modernc.org/sqlite" // the cookie store
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Open starts a plain window on page with the profile in profileDir.
func Open(bin, profileDir, page string) (*exec.Cmd, error) {
	win := exec.Command(bin, "--user-data-dir="+profileDir, "--no-first-run", "--no-default-browser-check",
		"--new-window", page)
	if err := win.Start(); err != nil {
		return nil, fmt.Errorf("opening %s: %w", filepath.Base(bin), err)
	}
	return win, nil
}

// Close asks the browser to quit and waits up to 15 s, then kills it.
// closed is closed when the process has exited.
func Close(win *exec.Cmd, closed <-chan struct{}) {
	closeWindow(win)
	select {
	case <-closed:
	case <-time.After(15 * time.Second):
		win.Process.Kill()
		<-closed
	}
}

// Chromium-family browsers, in order of preference; Edge comes with every
// Windows. Their debugging protocol (CDP) hands over the window's cookies,
// HttpOnly included.
func candidates() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, env := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			out = append(out,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
		}
		return out
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	}
	return []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser",
		"microsoft-edge-stable", "microsoft-edge", "brave", "brave-browser", "vivaldi-stable"}
}

// ErrNoBrowser means no Chromium-family browser is installed.
var ErrNoBrowser = errors.New("no Chrome, Edge, Brave or Chromium found to open the sign-in window")

func Find() (string, error) {
	for _, c := range candidates() {
		if filepath.IsAbs(c) {
			if _, err := os.Stat(c); err == nil {
				return c, nil
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", ErrNoBrowser
}

// CookieTime is when a cookie was created, last used and last changed
// (Updated: Chrome keeps Created when a cookie is overwritten; zero where
// the store has no such column).
type CookieTime struct{ Created, Accessed, Updated time.Time }

// CookieTimes reads the names and times of the profile's cookies whose
// host ends in domain from a snapshot of Chrome's cookie store.
func CookieTimes(profileDir, domain string) (map[string]CookieTime, error) {
	var src string
	for _, p := range []string{filepath.Join(profileDir, "Default", "Network", "Cookies"), filepath.Join(profileDir, "Default", "Cookies")} {
		if _, err := os.Stat(p); err == nil {
			src = p
			break
		}
	}
	if src == "" {
		return nil, os.ErrNotExist
	}
	tmp, err := os.MkdirTemp("", "misalatv-cookie-names-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dst := filepath.Join(tmp, "Cookies")
	if err := copyFile(src, dst); err != nil {
		return nil, err
	}
	if _, err := os.Stat(src + "-journal"); err == nil {
		copyFile(src+"-journal", dst+"-journal")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dst))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	// the service and its subdomains only: not a look-alike that ends the same
	const hosts = "(host_key = ? OR host_key = '.' || ? OR host_key LIKE '%.' || ?)"
	rows, err := db.Query("SELECT name, creation_utc, last_access_utc, last_update_utc FROM cookies WHERE "+hosts, domain, domain, domain)
	if err != nil {
		rows, err = db.Query("SELECT name, creation_utc, last_access_utc, 0 FROM cookies WHERE "+hosts, domain, domain, domain)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]CookieTime{}
	for rows.Next() {
		var name string
		var created, accessed, updated int64
		if rows.Scan(&name, &created, &accessed, &updated) == nil {
			t := CookieTime{Created: chromeTime(created), Accessed: chromeTime(accessed)}
			if updated > 0 {
				t.Updated = chromeTime(updated)
			}
			out[name] = t
		}
	}
	return out, rows.Err()
}

// chromeTime converts Chrome's microseconds since 1601 to a time.
func chromeTime(us int64) time.Time {
	const epochDiff = 11644473600 // seconds from 1601-01-01 to 1970-01-01
	return time.Unix(us/1e6-epochDiff, (us%1e6)*1e3)
}

// devtools opens the profile with no window and no page and runs fn with a
// call to the browser's debugging protocol, then closes it. On Linux and
// macOS it talks over a pipe only MiSalaTV holds: a debugging port on
// 127.0.0.1 would let any program or user of this computer read the
// profile's cookies meanwhile. Windows keeps the port (no pipe there).
func devtools(ctx context.Context, bin, profileDir string, fn func(call func(method string, params any, result any) error) error) error {
	args := []string{"--headless=new", "--user-data-dir=" + profileDir, "--no-first-run", "--no-default-browser-check"}
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	usePipe := runtime.GOOS != "windows"
	var toBrowser, fromBrowser, theirIn, theirOut *os.File
	if usePipe {
		var err error
		if theirIn, toBrowser, err = os.Pipe(); err != nil {
			return err
		}
		if fromBrowser, theirOut, err = os.Pipe(); err != nil {
			theirIn.Close()
			toBrowser.Close()
			return err
		}
		defer toBrowser.Close()
		defer fromBrowser.Close()
		args = append(args, "--remote-debugging-pipe")
	} else {
		os.Remove(portFile)
		args = append(args, "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1")
	}
	cmd := exec.Command(bin, append(args, "about:blank")...)
	if usePipe {
		cmd.ExtraFiles = []*os.File{theirIn, theirOut} // fds 3 and 4
	}
	err := cmd.Start()
	if usePipe {
		theirIn.Close() // the browser's ends: its copies stay open there
		theirOut.Close()
	}
	if err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	defer func() {
		// Browser.close writes the cookie store on the way out: let the
		// browser finish (Windows and macOS lost the writes when it was
		// killed right away), and kill it only if it hangs.
		select {
		case <-exited:
		case <-time.After(15 * time.Second):
			cmd.Process.Kill()
			<-exited
		}
	}()
	var send func(msg any) error
	var recv func(v any) error
	if usePipe {
		go func() { // a read on the pipe ends when the browser does
			select {
			case <-ctx.Done():
				cmd.Process.Kill()
			case <-exited:
			}
		}()
		in := bufio.NewReaderSize(fromBrowser, 64<<10)
		send = func(msg any) error {
			b, err := json.Marshal(msg)
			if err != nil {
				return err
			}
			_, err = toBrowser.Write(append(b, 0)) // one message, ended by a NUL
			return err
		}
		recv = func(v any) error {
			var buf []byte
			for {
				part, err := in.ReadSlice(0)
				buf = append(buf, part...)
				if len(buf) > 8<<20 {
					return errors.New("a message of more than 8 MB")
				}
				if err == bufio.ErrBufferFull {
					continue
				}
				if err != nil {
					return err
				}
				return json.Unmarshal(buf[:len(buf)-1], v)
			}
		}
	} else {
		ws, err := debuggerURL(ctx, portFile)
		if err != nil {
			cmd.Process.Kill() // nothing written yet: no need to wait
			return err
		}
		conn, _, err := websocket.Dial(ctx, ws, nil)
		if err != nil {
			cmd.Process.Kill()
			return fmt.Errorf("opening the browser session: %w", err)
		}
		defer conn.CloseNow()
		conn.SetReadLimit(8 << 20)
		send = func(msg any) error { return wsjson.Write(ctx, conn, msg) }
		recv = func(v any) error { return wsjson.Read(ctx, conn, v) }
	}
	id := 0
	call := func(method string, params any, result any) error {
		id++
		msg := map[string]any{"id": id, "method": method}
		if params != nil {
			msg["params"] = params
		}
		if err := send(msg); err != nil {
			return err
		}
		for {
			var m struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := recv(&m); err != nil {
				return fmt.Errorf("browser session: %w", err)
			}
			if m.ID != id {
				continue
			}
			if m.Error != nil {
				return fmt.Errorf("browser session: %s: %s", method, m.Error.Message)
			}
			if result != nil {
				return json.Unmarshal(m.Result, result)
			}
			return nil
		}
	}
	err = fn(call)
	call("Browser.close", nil, nil) // the store is written on the way out
	return err
}

// Visit opens page in the profile with no window, as the window of Open
// would, and returns the address it ends on, once that has stayed the same
// for settle (or after 30 s). The cookies the page renews stay in the profile.
func Visit(ctx context.Context, bin, profileDir, page string, settle time.Duration) (string, error) {
	last := ""
	err := devtools(ctx, bin, profileDir, func(call func(string, any, any) error) error {
		var tab struct {
			ID string `json:"targetId"`
		}
		if err := call("Target.createTarget", map[string]any{"url": page}, &tab); err != nil {
			return err
		}
		since, end := time.Now(), time.Now().Add(30*time.Second)
		for time.Now().Before(end) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
			var r struct {
				Targets []struct {
					ID  string `json:"targetId"`
					URL string `json:"url"`
				} `json:"targetInfos"`
			}
			if err := call("Target.getTargets", nil, &r); err != nil {
				return err
			}
			for _, t := range r.Targets {
				if t.ID == tab.ID && t.URL != last {
					last, since = t.URL, time.Now()
				}
			}
			if strings.HasPrefix(last, "http") && time.Since(since) >= settle {
				return nil
			}
		}
		return nil
	})
	return last, err
}

type devCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Path   string `json:"path"`
}

func cookiesIn(call func(string, any, any) error, domain string) ([]devCookie, error) {
	var r struct {
		Cookies []devCookie `json:"cookies"`
	}
	if err := call("Storage.getCookies", nil, &r); err != nil {
		return nil, err
	}
	var out []devCookie
	for _, c := range r.Cookies {
		if d := strings.TrimPrefix(c.Domain, "."); d == domain || strings.HasSuffix(d, "."+domain) { // the service and its subdomains, not evilnetflix.com
			out = append(out, c)
		}
	}
	return out, nil
}

// ReadCookies opens the profile with no window and no page, asks the
// browser for its cookies whose domain ends in domain over its debugging
// protocol and returns them by name.
func ReadCookies(ctx context.Context, bin, profileDir, domain string) (map[string]string, error) {
	out := map[string]string{}
	err := devtools(ctx, bin, profileDir, func(call func(string, any, any) error) error {
		cs, err := cookiesIn(call, domain)
		for _, c := range cs {
			out[c.Name] = c.Value
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReadGroups is ReadCookies for several services in one go: group says
// which one a cookie's domain (with no leading dot) belongs to, "" to leave
// it out. The result is by group, then by name.
func ReadGroups(ctx context.Context, bin, profileDir string, group func(domain string) string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	err := devtools(ctx, bin, profileDir, func(call func(string, any, any) error) error {
		var r struct {
			Cookies []devCookie `json:"cookies"`
		}
		if err := call("Storage.getCookies", nil, &r); err != nil {
			return err
		}
		for _, c := range r.Cookies {
			g := group(strings.TrimPrefix(c.Domain, "."))
			if g == "" {
				continue
			}
			if out[g] == nil {
				out[g] = map[string]string{}
			}
			out[g][c.Name] = c.Value
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// WriteCookies makes the profile's cookies for domain exactly these: the
// ones it had are deleted, these set on .domain (secure, a year).
// It hands a session kept elsewhere back to the browser.
func WriteCookies(ctx context.Context, bin, profileDir, domain string, cookies map[string]string) error {
	return devtools(ctx, bin, profileDir, func(call func(string, any, any) error) error {
		have, err := cookiesIn(call, domain)
		if err != nil {
			return err
		}
		// All of them go, kept names too: one left on another host (www.)
		// would be sent along with the new value.
		// (The browser target has no Network.deleteCookies: an expiry in
		// the past deletes.)
		var gone []map[string]any
		for _, c := range have {
			gone = append(gone, map[string]any{"name": c.Name, "value": "", "domain": c.Domain, "path": c.Path, "expires": 1})
		}
		if len(gone) > 0 {
			if err := call("Storage.setCookies", map[string]any{"cookies": gone}, nil); err != nil {
				return err
			}
		}
		exp := time.Now().AddDate(1, 0, 0).Unix()
		var set []map[string]any
		for k, v := range cookies {
			set = append(set, map[string]any{"name": k, "value": v, "domain": "." + domain, "path": "/", "secure": true, "expires": exp})
		}
		return call("Storage.setCookies", map[string]any{"cookies": set}, nil)
	})
}

// debuggerURL waits for the browser to write its debugging port.
func debuggerURL(ctx context.Context, portFile string) (string, error) {
	// a first start on a slow or busy computer (a new profile, an antivirus
	// scanning the browser) can take well over 30 seconds
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(portFile); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) == 2 {
				return "ws://127.0.0.1:" + strings.TrimSpace(lines[0]) + strings.TrimSpace(lines[1]), nil
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return "", errors.New("the browser did not open its debugging port")
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// LastVisit is the newest page the profile's window went to, from a
// snapshot of its own history (Chrome writes it with a lag of seconds).
// Zero when there is none.
func LastVisit(profileDir string) (url string, at time.Time, err error) {
	src := filepath.Join(profileDir, "Default", "History")
	if _, err := os.Stat(src); err != nil {
		return "", time.Time{}, err
	}
	tmp, err := os.MkdirTemp("", "misalatv-history-")
	if err != nil {
		return "", time.Time{}, err
	}
	defer os.RemoveAll(tmp)
	dst := filepath.Join(tmp, "History")
	if err := copyFile(src, dst); err != nil {
		return "", time.Time{}, err
	}
	if _, err := os.Stat(src + "-journal"); err == nil {
		copyFile(src+"-journal", dst+"-journal")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dst))
	if err != nil {
		return "", time.Time{}, err
	}
	defer db.Close()
	var us int64
	err = db.QueryRow("SELECT u.url, v.visit_time FROM visits v JOIN urls u ON u.id = v.url ORDER BY v.visit_time DESC LIMIT 1").Scan(&url, &us)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, nil
	}
	if err != nil {
		return "", time.Time{}, err
	}
	return url, chromeTime(us), nil
}
