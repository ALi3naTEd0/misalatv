package chromium

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	dir := t.TempDir()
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

// Visit follows the page where it goes and leaves its cookies in the profile.
func TestVisit(t *testing.T) {
	bin, err := Find()
	if err != nil || testing.Short() {
		t.Skip("no browser")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/end", http.StatusFound) })
	mux.HandleFunc("/end", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "renewed", Value: "yes", Path: "/", MaxAge: 3600})
		w.Write([]byte("<p>ok</p>"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	at, err := Visit(ctx, bin, dir, srv.URL+"/start", time.Second)
	if err != nil || at != srv.URL+"/end" {
		t.Fatalf("ends on %q, %v", at, err)
	}
	c, err := ReadCookies(ctx, bin, dir, "127.0.0.1")
	if err != nil || c["renewed"] != "yes" {
		t.Errorf("cookies %v, %v", c, err)
	}
}
