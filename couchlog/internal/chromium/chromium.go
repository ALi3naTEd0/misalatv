// Package chromium opens a sign-in window in a Chromium-family browser
// with Couchlog's own profile and reads that profile's session back, for
// services that only say what you watched to a signed-in account (Netflix,
// Prime Video). Your password never reaches Couchlog: you type it in the
// browser, and only the resulting cookies are kept.
package chromium

import (
	"context"
	"database/sql"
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

// CookieTime is when a cookie was created and last used.
type CookieTime struct{ Created, Accessed time.Time }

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
	tmp, err := os.MkdirTemp("", "couchlog-cookie-names-")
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
	rows, err := db.Query("SELECT name, creation_utc, last_access_utc FROM cookies WHERE host_key LIKE ?", "%"+domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]CookieTime{}
	for rows.Next() {
		var name string
		var created, accessed int64
		if rows.Scan(&name, &created, &accessed) == nil {
			out[name] = CookieTime{chromeTime(created), chromeTime(accessed)}
		}
	}
	return out, rows.Err()
}

// chromeTime converts Chrome's microseconds since 1601 to a time.
func chromeTime(us int64) time.Time {
	const epochDiff = 11644473600 // seconds from 1601-01-01 to 1970-01-01
	return time.Unix(us/1e6-epochDiff, (us%1e6)*1e3)
}

// ReadCookies opens the profile with no window and no page, asks the
// browser for its cookies whose domain ends in domain over its debugging protocol and
// closes it.
func ReadCookies(ctx context.Context, bin, profileDir, domain string) (map[string]string, error) {
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	os.Remove(portFile)
	cmd := exec.Command(bin, "--headless=new", "--user-data-dir="+profileDir, "--remote-debugging-port=0",
		"--remote-debugging-address=127.0.0.1", "--no-first-run", "--no-default-browser-check", "about:blank")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	ws, err := debuggerURL(ctx, portFile)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.Dial(ctx, ws, nil)
	if err != nil {
		return nil, fmt.Errorf("reading the browser session: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(8 << 20)
	if err := wsjson.Write(ctx, conn, map[string]any{"id": 1, "method": "Storage.getCookies"}); err != nil {
		return nil, err
	}
	for {
		var m struct {
			ID     int `json:"id"`
			Result struct {
				Cookies []struct {
					Name   string `json:"name"`
					Value  string `json:"value"`
					Domain string `json:"domain"`
				} `json:"cookies"`
			} `json:"result"`
		}
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return nil, fmt.Errorf("reading the browser session: %w", err)
		}
		if m.ID != 1 {
			continue
		}
		out := map[string]string{}
		for _, c := range m.Result.Cookies {
			if strings.HasSuffix(c.Domain, domain) {
				out[c.Name] = c.Value
			}
		}
		wsjson.Write(ctx, conn, map[string]any{"id": 2, "method": "Browser.close"})
		return out, nil
	}
}

// debuggerURL waits for the browser to write its debugging port.
func debuggerURL(ctx context.Context, portFile string) (string, error) {
	deadline := time.Now().Add(30 * time.Second)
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
