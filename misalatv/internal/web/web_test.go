package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServesTheAppAndFallsBackToIndex(t *testing.T) {
	h := Handler()
	for _, p := range []string{"/", "/history", "/favicon.svg"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
		if p != "/favicon.svg" && !strings.Contains(rec.Body.String(), `<div id="app">`) {
			t.Errorf("%s: not the app", p)
		}
	}
}

func TestBuildIsTheBundleTheIndexLoads(t *testing.T) {
	b := Build()
	if !strings.HasSuffix(b, ".js") {
		t.Fatalf("build %q", b)
	}
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rec.Body.String(), "/assets/"+b) {
		t.Fatal("index.html does not load the build it names")
	}
	rec = httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/sw.js", nil))
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") || !strings.Contains(rec.Body.String(), "unregister") {
		t.Fatalf("the old service worker's replacement: %q", ct)
	}
}

// The TV and phone apps already installed (beta 9 and before) look for a
// computer on the network whose page says this name.
func TestInstalledAppsStillFindIt(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rec.Body.String(), "MiSalaTV") {
		t.Error("the page no longer says MiSalaTV: apps already installed would not find it")
	}
}
