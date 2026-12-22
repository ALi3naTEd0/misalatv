package chromium

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Handing a session back to a profile replaces its cookies for the domain:
// the new values are there and the ones not handed back are gone. Needs a
// Chrome-family browser; skipped without one or with -short.
func TestWriteThenReadCookies(t *testing.T) {
	bin, err := Find()
	if err != nil || testing.Short() {
		t.Skip("no browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute) // three browser starts; a CI machine's first is slow
	defer cancel()
	dir := profileFor(t)
	if err := WriteCookies(ctx, bin, dir, "example.test", map[string]string{"a": "1", "old": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteCookies(ctx, bin, dir, "example.test", map[string]string{"a": "2", "b": "3"}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCookies(ctx, bin, dir, "example.test")
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != "2" || got["b"] != "3" {
		t.Errorf("cookies %v", got)
	}
	if _, ok := got["old"]; ok {
		t.Error("a cookie not handed back stayed")
	}
	times, err := CookieTimes(dir, "example.test")
	if err != nil || len(times) != 2 {
		t.Errorf("times %v %v", times, err)
	}
}

// The Store package's test (packaging/windows/msix/test.ps1) starts this one
// inside the package, where there is no console and no way to set TEMP: the
// profile goes in the app's own AppData, as MiSalaTV's does.
var inAppData = flag.String("appdata", "", "keep the profile in AppData and write the output to this file")

func TestMain(m *testing.M) {
	flag.Parse()
	if *inAppData == "" {
		os.Exit(m.Run())
	}
	f, err := os.Create(*inAppData)
	if err != nil {
		os.Exit(2)
	}
	os.Stdout, os.Stderr = f, f
	code := m.Run()
	fmt.Fprintln(f, "exit", code)
	f.Close()
	os.Exit(code)
}

func profileFor(t *testing.T) string {
	if *inAppData == "" {
		return t.TempDir()
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "misalatv", "test-browser")
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Logf("the browser gets %s", realDir(dir))
	return dir
}
