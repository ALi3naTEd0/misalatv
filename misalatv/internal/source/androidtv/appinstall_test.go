package androidtv

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAppReleaseWants(t *testing.T) {
	for _, c := range []struct {
		ours, box string
		want      bool
	}{
		{"0.1.0-beta.4", "", true},                    // not on the box
		{"0.1.0-beta.4", "0.1.0-beta.3", true},        // older
		{"0.1.0", "0.1.0-beta.9", true},               // a beta before the release
		{"0.1.0-beta.4", "0.1.0-beta.4", false},       // the same
		{"0.1.0-beta.3", "0.1.0-beta.4", false},       // newer on the box: never down
		{"0.1.0-beta.4", "0.0.0-dev.quality4", false}, // a hand build on the box: left alone
		{"0.0.0-dev.abc1234", "", false},              // this MiSalaTV is a hand build: no release
		{"0.1.0-beta.3-dev.110.gabc1234", "", false},  // built after a release (packaging/version.sh)
		{"0.1.0-beta.4", "0.1.0-beta.3-dev.110.gabc1234", false},
		{"0.0.0-dryrun.abc1234", "", false},
		{"", "", false},
	} {
		if got := (&AppRelease{Version: c.ours}).Wants(c.box); got != c.want {
			t.Errorf("ours %q, box %q: %v, want %v", c.ours, c.box, got, c.want)
		}
	}
	var none *AppRelease
	if none.Wants("") {
		t.Error("no release wants something")
	}
}

// a release on a test server: the APK and checksums.txt under /v<version>/
func releaseServer(t *testing.T, ver string, apk []byte, sum string) (*httptest.Server, *int) {
	if sum == "" {
		h := sha256.Sum256(apk)
		sum = hex.EncodeToString(h[:])
	}
	gets := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gets++
		switch r.URL.Path {
		case "/v" + ver + "/checksums.txt":
			w.Write([]byte("abc  misalatv_" + ver + "_linux_amd64.tar.gz\n" + sum + "  misalatv-androidtv_" + ver + ".apk\n"))
		case "/v" + ver + "/misalatv-androidtv_" + ver + ".apk":
			w.Write(apk)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, gets
}

func TestAppReleaseFetch(t *testing.T) {
	apk := bytes.Repeat([]byte("PK apk "), 1000)
	srv, gets := releaseServer(t, "0.1.0", apk, "")
	a := &AppRelease{Version: "0.1.0", Dir: t.TempDir(), BaseURL: srv.URL}
	path, err := a.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, apk) {
		t.Error("the kept APK is not the release's")
	}
	n := *gets
	if _, err := a.Fetch(context.Background()); err != nil || *gets != n {
		t.Errorf("a second fetch downloaded again (%v)", err)
	}

	// a download that does not match the release's checksum is not kept
	bad, _ := releaseServer(t, "0.1.0", apk, "00"+hex.EncodeToString(make([]byte, 31)))
	b := &AppRelease{Version: "0.1.0", Dir: t.TempDir(), BaseURL: bad.URL}
	if _, err := b.Fetch(context.Background()); err == nil {
		t.Error("a mismatching APK was accepted")
	}
	if left, _ := filepath.Glob(filepath.Join(b.Dir, "*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// MiSalaTV finds an older app on the box, installs its release's and lets it
// read what plays. Its pairing is expected only for a first install on the
// box whose serial is on record: not after an update, not for a host that
// only answers ADB at the box's address.
func TestInstallAppOverADB(t *testing.T) {
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "adbkey"))
	if err != nil {
		t.Fatal(err)
	}
	apk := bytes.Repeat([]byte("0123456789"), 30_000) // 300 KB: several packets
	srv, _ := releaseServer(t, "0.2.0", apk, "")
	d := &fakeADBD{trusted: []*rsa.PublicKey{&key.priv.PublicKey}, shell: map[string]string{
		"dumpsys package " + AppPackage + " | grep -m1 versionName=": "    versionName=0.1.0\n",
		"getprop ro.serialno": "ABC123\n",
	}}
	d.start(t)
	var told string
	s := &Source{Addr: d.addr, Serial: "ABC123", Release: &AppRelease{Version: "0.2.0", Dir: t.TempDir(), BaseURL: srv.URL},
		AppInstalled: func(host string, _ func(context.Context, string) string) { told = host }}
	if err := s.installApp(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !bytes.Equal(d.installed, apk) {
		t.Fatalf("the box got %d bytes, want the %d of the APK", len(d.installed), len(apk))
	}
	for _, cmd := range []string{"pm grant " + AppPackage + " android.permission.DUMP",
		allowListener} {
		if !slices.Contains(d.ran, cmd) {
			t.Errorf("did not run %q", cmd)
		}
	}
	if told != "" {
		t.Errorf("an update said a pairing is expected (%q)", told)
	}
	// a first install: expected
	d.installed = nil
	d.shell["dumpsys package "+AppPackage+" | grep -m1 versionName="] = ""
	d.mu.Unlock()
	if err := s.installApp(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	if told != "127.0.0.1" {
		t.Errorf("first install: AppInstalled told %q", told)
	}
	// a first install on a host that is not the box on record: not expected
	told, d.installed = "", nil
	d.shell["getprop ro.serialno"] = "OTHER\n"
	d.mu.Unlock()
	if err := s.installApp(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	if told != "" {
		t.Errorf("another host was taken for the box (%q)", told)
	}
	d.shell["getprop ro.serialno"] = "ABC123\n"
	d.shell["dumpsys package "+AppPackage+" | grep -m1 versionName="] = "    versionName=0.1.0\n"

	// the same version on the box: nothing downloaded or installed
	d.installed = nil
	d.shell["dumpsys package "+AppPackage+" | grep -m1 versionName="] = "    versionName=0.2.0\n"
	d.mu.Unlock()
	err = s.installApp(context.Background(), key)
	time.Sleep(10 * time.Millisecond)
	d.mu.Lock()
	if err != nil || d.installed != nil {
		t.Errorf("installed again over the same version (%v)", err)
	}

	// installed by hand on a Fire TV: its settings have no notification
	// access to give, so it is given here; on another TV it is the person's
	for _, c := range []struct {
		maker string
		gives bool
	}{{"Xiaomi", false}, {"Amazon", true}} {
		d.ran = nil
		d.shell["getprop ro.product.manufacturer"] = c.maker + "\n"
		d.mu.Unlock()
		err = s.installApp(context.Background(), key)
		d.mu.Lock()
		if err != nil || d.installed != nil || slices.Contains(d.ran, allowListener) != c.gives {
			t.Errorf("%s with the app already there: gave access %v (%v)", c.maker, !c.gives, err)
		}
	}
}

// A box that is off when it is looked at, or a download that fails, is tried
// again soon; one that was seen waits its hours.
func TestInstallAppLater(t *testing.T) {
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "adbkey"))
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := releaseServer(t, "0.2.0", []byte("apk"), "")
	d := &fakeADBD{trusted: []*rsa.PublicKey{&key.priv.PublicKey}, shell: map[string]string{
		"dumpsys package " + AppPackage + " | grep -m1 versionName=": "    versionName=0.1.0\n",
	}}
	d.start(t)
	for _, c := range []struct {
		name, addr, version string
		later               time.Duration
	}{
		{"off", "127.0.0.1:1", "0.2.0", appBoxOff},
		{"no download", d.addr, "0.3.0", appNoDownload},
		{"installed", d.addr, "0.2.0", 0},
	} {
		s := &Source{Addr: c.addr, Release: &AppRelease{Version: c.version, Dir: t.TempDir(), BaseURL: srv.URL}}
		s.installApp(context.Background(), key)
		if got := time.Duration(s.appLater.Load()); got != c.later {
			t.Errorf("%s: again soon %v, want %v", c.name, got, c.later)
		}
	}
}

// MiSalaTV reads the code the box's app shows for a pairing request with
// dumpsys, and only a well-formed one.
func TestAppPairCode(t *testing.T) {
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "adbkey"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := "dumpsys activity service " + AppPackage + "/tv.misala.app.SessionListener pair "
	d := &fakeADBD{trusted: []*rsa.PublicKey{&key.priv.PublicKey}, shell: map[string]string{
		cmd + "abc123": "SERVICE tv.misala.androidtv/tv.misala.app.SessionListener 1 pid=1\npair-code=482193\n",
		cmd + "other":  "pair-code=12\n",
	}}
	d.start(t)
	s := &Source{Addr: d.addr}
	if got := s.appPairCode(context.Background(), key, "abc123"); got != "482193" {
		t.Fatalf("code %q", got)
	}
	if got := s.appPairCode(context.Background(), key, "other"); got != "" {
		t.Fatalf("a malformed code was taken: %q", got)
	}
	if got := s.appPairCode(context.Background(), key, "x; reboot"); got != "" {
		t.Fatalf("an id that is not an id reached the shell: %q", got)
	}
}

// The command that lets the app read what plays, run by a real shell with a
// stand-in for Android's own commands: 8.1 and later have one for it, before
// that (Fire OS 6) the setting is written, and nobody in it is lost.
func TestAllowListener(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh here")
	}
	me := AppPackage + "/tv.misala.app.SessionListener"
	for _, c := range []struct{ sdk, had, want string }{
		{"28", "x/y", "cmd notification allow_listener " + me},
		{"25", "null", "settings put secure enabled_notification_listeners " + me},
		{"25", "", "settings put secure enabled_notification_listeners " + me},
		{"25", "x/y", "settings put secure enabled_notification_listeners x/y:" + me},
		{"25", "x/y:" + me, ""},
	} {
		fake := `getprop() { echo ` + c.sdk + `; }; cmd() { echo "cmd $*"; }; settings() { if [ "$1" = get ]; then echo "` + c.had + `"; else echo "settings $*"; fi; }; `
		out, err := exec.Command(sh, "-c", fake+allowListener).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("Android %s with %q: %q %v, want %q", c.sdk, c.had, out, err, c.want)
		}
	}
}
