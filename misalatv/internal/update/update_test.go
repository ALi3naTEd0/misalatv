package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// github stands in for the releases: each version with its files.
func github(t *testing.T, files map[string][]byte, versions ...string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases.json" {
			type asset struct {
				Name string `json:"name"`
			}
			var out []map[string]any
			for _, v := range versions {
				out = append(out, map[string]any{"tag_name": v, "assets": []asset{{"checksums.txt"}, {assetName(v)}}})
			}
			json.NewEncoder(w).Encode(out)
			return
		}
		b, ok := files[filepath.Base(r.URL.Path)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func assetName(tag string) string { return asset(strings.TrimPrefix(tag, "v")) }

func newUpdater(t *testing.T, version string, srv *httptest.Server) *Updater {
	u := &Updater{Version: version, Dir: t.TempDir(), Exe: filepath.Join(t.TempDir(), "misalatv"),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BaseURL: srv.URL, API: srv.URL + "/releases.json",
		Auto: func(context.Context) bool { return true }, Busy: func(context.Context) bool { return false }, Restart: func() {}}
	if !u.Init() {
		t.Fatal("does not update")
	}
	u.how = HowSelf
	return u
}

func TestLook(t *testing.T) {
	srv := github(t, nil, "extension-v0.2.0", "v0.2.0-beta.1", "v0.1.0-beta.10", "v0.1.0-beta.9", "v0.1.0", "v0.3.0-dryrun.1")
	for _, c := range []struct{ has, want string }{
		{"0.1.0-beta.9", "0.2.0-beta.1"}, // 10 is after 9, and a beta gets betas
		{"0.1.0-beta.10", "0.2.0-beta.1"},
		{"0.0.9", "0.1.0"}, // a finished version gets no beta
		{"0.1.0", ""},
		{"0.2.0-beta.1", ""},
	} {
		got, err := newUpdater(t, c.has, srv).look(context.Background())
		if err != nil || got != c.want {
			t.Errorf("%s: %q (%v), want %q", c.has, got, err, c.want)
		}
	}
}

func TestHandBuildsNeverUpdate(t *testing.T) {
	for _, v := range []string{"dev", "", "0.1.0-beta.6-dev.3.gabc1234", "0.0.0-dryrun.abc"} {
		if (&Updater{Version: v}).Init() {
			t.Errorf("%q updates", v)
		}
	}
}

func TestHow(t *testing.T) {
	if exists("/.dockerenv") || exists("/run/.containerenv") {
		t.Skip("in a container")
	}
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	was := systemUpdates
	defer func() { systemUpdates = was }()
	systemUpdates = nil
	if got := howFor("linux", "/usr/bin/misalatv", false); got != HowPackage {
		t.Errorf("a package without the repository: %s", got)
	}
	systemUpdates = []string{filepath.Join(dir, "none"), dir}
	for _, c := range []struct {
		goos, exe string
		packaged  bool
		want      string
	}{
		{"windows", filepath.Join(dir, "Programs", "MiSalaTV", "misalatv.exe"), false, HowSelf},
		{"windows", filepath.Join(dir, "Downloads", "misalatv.exe"), false, HowPackage},
		{"windows", filepath.Join(dir, "misalatv.exe"), true, HowStore},
		{"linux", "/usr/bin/misalatv", false, HowSystem},
		{"darwin", "/usr/local/bin/misalatv", false, HowPackage},
		{"linux", filepath.Join(dir, "misalatv"), false, HowSelf},
	} {
		if got := howFor(c.goos, c.exe, c.packaged); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.goos, c.exe, got, c.want)
		}
	}
}

func TestStep(t *testing.T) {
	const v = "0.1.0-beta.7"
	pkg := []byte("the release")
	sum := sha256.Sum256(pkg)
	files := map[string][]byte{asset(v): pkg, "checksums.txt": []byte(hex.EncodeToString(sum[:]) + "  " + asset(v) + "\n")}
	u := newUpdater(t, "0.1.0-beta.6", github(t, files, "v"+v))
	ctx := context.Background()
	auto, busy, puts := false, true, 0
	u.Auto = func(context.Context) bool { return auto }
	u.Busy = func(context.Context) bool { return busy }
	u.install = func(context.Context, string, string) error { puts++; return io.ErrUnexpectedEOF }

	u.step(ctx, false)
	if st := u.State(ctx); puts != 0 || st.Latest != v || st.How != HowSelf {
		t.Fatalf("automatic off: %d installs, %+v", puts, st)
	}
	auto = true
	if w := u.step(ctx, false); puts != 0 || w != busyWait {
		t.Fatalf("something plays: %d installs, waits %s", puts, w)
	}
	busy = false
	good := files["checksums.txt"]
	files["checksums.txt"] = []byte(strings.Repeat("0", 64) + "  " + asset(v) + "\n")
	u.step(ctx, false)
	if st := u.State(ctx); puts != 0 || st.Error == "" || st.Working {
		t.Fatalf("a wrong checksum: %d installs, %+v", puts, st)
	}
	files["checksums.txt"] = good
	u.step(ctx, false) // a download that failed is tried again
	u.step(ctx, false) // an install that failed is not
	if st := u.State(ctx); puts != 1 || st.Error == "" || st.Working {
		t.Fatalf("a failing install: %d installs, %+v", puts, st)
	}
	if err := u.Now(); err != nil { // unless you ask
		t.Fatal(err)
	}
	busy = true
	if u.step(ctx, true); puts != 2 {
		t.Fatalf("Update now: %d installs", puts)
	}
	u.how = HowPackage
	if u.Now() == nil {
		t.Error("a package was updated by itself")
	}
}

func TestReplace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the installer replaces it on Windows")
	}
	pack := func(says string) string {
		prog := []byte("#!/bin/sh\necho misalatv " + says + "\n")
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "misalatv_x/LICENSE", Typeflag: tar.TypeReg, Size: 2, Mode: 0o644})
		tw.Write([]byte("hi"))
		tw.WriteHeader(&tar.Header{Name: "misalatv_x/misalatv", Typeflag: tar.TypeReg, Size: int64(len(prog)), Mode: 0o755})
		tw.Write(prog)
		tw.Close()
		gz.Close()
		p := filepath.Join(t.TempDir(), "a.tar.gz")
		os.WriteFile(p, b.Bytes(), 0o600)
		return p
	}
	exe := filepath.Join(t.TempDir(), "misalatv")
	os.WriteFile(exe, []byte("old"), 0o755)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := replace(ctx, pack("0.0.1"), exe, "0.1.0"); err == nil {
		t.Error("another version was put in place")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Error("the old program was touched")
	}
	if err := replace(ctx, pack("0.1.0"), exe, "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Contains(b, []byte("0.1.0")) {
		t.Error("the new program is not in place")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "*")); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}

// About asks when it opens: a release out since the last look shows at once
// and goes in as any other, and asking again and again does not ask GitHub.
func TestCheck(t *testing.T) {
	const v = "0.1.0-beta.7"
	u := newUpdater(t, "0.1.0-beta.6", github(t, nil, "v"+v))
	ctx := context.Background()
	if err := u.Check(ctx); err != nil || u.State(ctx).Latest != v {
		t.Fatalf("%v, %+v", err, u.State(ctx))
	}
	if len(u.soon) != 1 {
		t.Error("what it found waits for the next look")
	}
	u.API = "http://127.0.0.1:1/"
	if err := u.Check(ctx); err != nil {
		t.Errorf("asked again within the minute: %v", err)
	}
	u.looked = time.Time{}
	if err := u.Check(ctx); err == nil || u.State(ctx).Latest != v {
		t.Errorf("no network: %v, %+v", err, u.State(ctx))
	}
}

func TestBase(t *testing.T) {
	for v, want := range map[string]string{
		"0.1.0-beta.9":                 "0.1.0-beta.9",
		"0.1.0-beta.9-dev.24.g251f4b9": "0.1.0-beta.9",
		"0.1.0-dev.3.gabc1234":         "0.1.0",
		"0.0.0-dev.abc1234":            "0.0.0-dev.abc1234",
		"dev":                          "dev",
	} {
		if got := Base(v); got != want {
			t.Errorf("Base(%q) = %q, want %q", v, got, want)
		}
	}
}
