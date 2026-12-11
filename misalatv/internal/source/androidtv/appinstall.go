package androidtv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

// AppRelease is MiSalaTV's app for TVs as published with this MiSalaTV's
// release (misalatv-androidtv_<version>.apk), which MiSalaTV installs on
// the box over ADB when it is missing or older: nobody downloads it by
// hand. A hand build of MiSalaTV (no release) installs nothing, and an app
// built by hand on the box is left alone.
type AppRelease struct {
	Version string       // this MiSalaTV's version
	Dir     string       // where the downloaded APK is kept
	HTTP    *http.Client // nil = a client with a 5 minute timeout
	BaseURL string       // where releases are downloaded from; "" = GitHub's

	mu sync.Mutex
}

const releasesURL = "https://github.com/ALi3naTEd0/misalatv/releases/download"

func (a *AppRelease) name() string { return "misalatv-androidtv_" + a.Version + ".apk" }

// Wants says whether the box should get this release's app, given the
// version it has ("" = none).
func (a *AppRelease) Wants(installed string) bool {
	if a == nil || !released(a.Version) {
		return false
	}
	if installed == "" {
		return true
	}
	return released(installed) && semver.Compare("v"+installed, "v"+a.Version) < 0
}

// released: a version a release carries (0.1.0, 0.1.0-beta.3), not a hand
// build's (0.0.0-dev.abc1234) or a dry run's.
func released(v string) bool {
	return semver.IsValid("v"+v) && !strings.Contains(v, "dev") && !strings.Contains(v, "dryrun")
}

// Fetch downloads the release's APK, checked against the release's
// checksums.txt, once; the path of the kept copy.
func (a *AppRelease) Fetch(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.Dir, a.name())
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	base := a.BaseURL
	if base == "" {
		base = releasesURL
	}
	base += "/v" + a.Version + "/"
	hc := a.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	get := func(name string, limit int64, w io.Writer) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		if err != nil {
			return err
		}
		resp, err := hc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s", name, resp.Status)
		}
		n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
		if err == nil && n > limit {
			err = fmt.Errorf("%s: larger than %d bytes", name, limit)
		}
		return err
	}
	var sums strings.Builder
	if err := get("checksums.txt", 64<<10, &sums); err != nil {
		return "", err
	}
	want := ""
	for _, line := range strings.Split(sums.String(), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == a.name() {
			want = f[0]
		}
	}
	if want == "" {
		return "", fmt.Errorf("the release lists no %s", a.name())
	}
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(a.Dir, ".apk-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	err = get(a.name(), 200<<20, io.MultiWriter(tmp, h))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("%s does not match the release's checksum", a.name())
	}
	return path, os.Rename(tmp.Name(), path)
}

// appEvery: how often the box's app is looked at (a new MiSalaTV
// release, or the app removed).
const appEvery = 6 * time.Hour

// checkApp installs or updates MiSalaTV's app on the box when this
// MiSalaTV's release has a newer one, on a connection of its own (it may
// take minutes), and lets it read what plays: notification access (what
// lets it read other apps' media sessions; it reads no notifications) and
// the quality it reads with DUMP. Once at a time.
func (s *Source) checkApp(ctx context.Context, key *Key) {
	if s.Release == nil || !released(s.Release.Version) { // a hand build: nothing to install
		return
	}
	if !s.appBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.appBusy.Store(false)
		if err := s.installApp(ctx, key); err != nil {
			s.log().Info("Android TV: could not install MiSalaTV's app on the box", "err", err)
		}
	}()
}

func (s *Source) installApp(ctx context.Context, key *Key) error {
	c, err := dialADB(ctx, s.addr(), key, 0)
	if err != nil {
		return nil // away: next time
	}
	defer c.Close()
	out, err := c.Shell("dumpsys package "+AppPackage+" | grep -m1 versionName=", 20*time.Second)
	if err != nil {
		return err
	}
	installed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "versionName="))
	if !s.Release.Wants(installed) {
		return nil
	}
	path, err := s.Release.Fetch(ctx)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	s.log().Info("Android TV: installing MiSalaTV's app on the box", "version", s.Release.Version, "had", installed)
	said, err := c.Install(f, st.Size(), 5*time.Minute)
	if err != nil || !strings.Contains(said, "Success") {
		return errors.Join(err, fmt.Errorf("the box said %q", said))
	}
	// Its pairing is expected only for a first install on the box MiSalaTV
	// already knows (its serial on record): an update finds the app
	// linked already, and a host that merely answers ADB at that address
	// is not taken for the box.
	if s.AppInstalled != nil && installed == "" && s.Serial != "" && serialOf(c) == s.Serial {
		host, _, _ := net.SplitHostPort(c.c.RemoteAddr().String())
		// its pairing is expected: no code to type, MiSalaTV reads it
		s.AppInstalled(host, func(ctx context.Context, id string) string { return s.appPairCode(ctx, key, id) })
	}
	for _, cmd := range []string{
		"pm grant " + AppPackage + " android.permission.DUMP",
		"cmd notification allow_listener " + AppPackage + "/tv.misala.app.SessionListener",
	} {
		if out, err := c.Shell(cmd, 20*time.Second); err != nil || strings.TrimSpace(out) != "" {
			s.log().Info("Android TV: the app could not be let read what plays", "cmd", cmd, "err", err, "out", strings.TrimSpace(out))
		}
	}
	s.log().Info("Android TV: MiSalaTV's app is on the box", "version", s.Release.Version)
	return nil
}

// appPairCode is the code the box's app shows for its pairing request id,
// read with dumpsys (which needs DUMP: ADB has it, other apps do not), or "".
func (s *Source) appPairCode(ctx context.Context, key *Key, id string) string {
	if !pairIDRe.MatchString(id) {
		return ""
	}
	c, err := dialADB(ctx, s.addr(), key, 0)
	if err != nil {
		return ""
	}
	defer c.Close()
	out, err := c.Shell("dumpsys activity service "+AppPackage+"/tv.misala.app.SessionListener pair "+id, 20*time.Second)
	if err != nil {
		return ""
	}
	if m := pairCodeRe.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

var (
	pairIDRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	pairCodeRe = regexp.MustCompile(`(?m)^pair-code=([0-9]{6})$`)
)
