package androidtv

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/update"
)

// AppRelease is MiSalaTV's app for TVs as published with this MiSalaTV's
// release (misalatv-androidtv_<version>.apk), which MiSalaTV installs on
// the box over ADB when it is missing or older: nobody downloads it by
// hand. A MiSalaTV that comes from no release installs nothing, and an app
// built by hand on the box is left alone.
type AppRelease struct {
	Version string       // the release this MiSalaTV is, or was built after (update.Base)
	Dir     string       // where the downloaded APK is kept
	HTTP    *http.Client // nil = a client with a 5 minute timeout
	BaseURL string       // where releases are downloaded from; "" = GitHub's

	mu sync.Mutex
}

func (a *AppRelease) name() string { return "misalatv-androidtv_" + a.Version + ".apk" }

// Wants says whether the box should get this release's app, given the
// version it has ("" = none).
func (a *AppRelease) Wants(installed string) bool {
	if a == nil || !update.Released(a.Version) {
		return false
	}
	if installed == "" {
		return true
	}
	return update.Released(installed) && update.Newer(installed, a.Version)
}

// Fetch downloads the release's APK, checked against the release's
// checksums.txt, once; the path of the kept copy.
func (a *AppRelease) Fetch(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return update.Fetch(ctx, a.HTTP, a.BaseURL, a.Version, a.name(), a.Dir)
}

// appEvery: how often the box's app is looked at (a new MiSalaTV
// release, or the app removed).
const appEvery = 6 * time.Hour

// How soon again when the box was off (a computer turned on before the TV),
// or when the download failed.
const (
	appBoxOff     = 2 * time.Minute
	appNoDownload = 30 * time.Minute
)

// checkApp installs or updates MiSalaTV's app on the box when this
// MiSalaTV's release has a newer one, on a connection of its own (it may
// take minutes), and lets it read what plays: notification access (what
// lets it read other apps' media sessions; it reads no notifications) and
// the quality it reads with DUMP. Once at a time.
func (s *Source) checkApp(ctx context.Context, key *Key) {
	if s.Release == nil || !update.Released(s.Release.Version) { // a hand build: nothing to install
		return
	}
	if !s.appBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.appBusy.Store(false)
		if err := s.installApp(ctx, key); err != nil {
			s.log().Info("Android TV: could not install misala.tv's app on the box", "err", err)
		}
	}()
}

func (s *Source) installApp(ctx context.Context, key *Key) error {
	c, err := dialADB(ctx, s.addr(), key, 0)
	if err != nil {
		s.appLater.Store(int64(appBoxOff))
		return nil
	}
	defer c.Close()
	out, err := c.Shell("dumpsys package "+AppPackage+" | grep -m1 versionName=", 20*time.Second)
	if err != nil {
		return err
	}
	installed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "versionName="))
	if !s.Release.Wants(installed) {
		if installed != "" {
			// installed by hand on a Fire TV: its settings are not known to
			// offer notification access (on other TVs it is yours to give)
			if maker, err := c.Shell("getprop ro.product.manufacturer", 20*time.Second); err == nil && strings.TrimSpace(maker) == "Amazon" {
				s.letAppRead(c)
			}
		}
		return nil
	}
	path, err := s.Release.Fetch(ctx)
	if err != nil {
		s.appLater.Store(int64(appNoDownload))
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
	s.log().Info("Android TV: installing misala.tv's app on the box", "version", s.Release.Version, "had", installed)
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
	s.letAppRead(c)
	s.log().Info("Android TV: misala.tv's app is on the box", "version", s.Release.Version)
	return nil
}

// letAppRead gives the app on the box what it needs to read what plays.
func (s *Source) letAppRead(c *adbConn) {
	for _, cmd := range []string{
		"pm grant " + AppPackage + " android.permission.DUMP",
		allowListener,
	} {
		if out, err := c.Shell(cmd, 20*time.Second); err != nil || strings.TrimSpace(out) != "" {
			s.log().Info("Android TV: the app could not be let read what plays", "cmd", cmd, "err", err, "out", strings.TrimSpace(out))
		}
	}
}

// allowListener gives the app notification access. Before Android 8.1 there is
// no command for it (Fire OS 6 is 7.1): there the setting itself is written,
// keeping who was in it.
const allowListener = `l=` + AppPackage + `/tv.misala.app.SessionListener; ` +
	`if [ "$(getprop ro.build.version.sdk)" -ge 27 ]; then cmd notification allow_listener $l; else ` +
	`o=$(settings get secure enabled_notification_listeners); ` +
	`case ":$o:" in *":$l:"*) ;; "::"|":null:") settings put secure enabled_notification_listeners $l ;; ` +
	`*) settings put secure enabled_notification_listeners "$o:$l" ;; esac; fi`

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
