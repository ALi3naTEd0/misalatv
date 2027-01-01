package identify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestRoleOfOneself(t *testing.T) {
	for in, want := range map[string]string{"Self": "", "Self - Host": "Host", "Self – Host": "Host", "Herself (archive)": "archive", "Selfish": "Selfish"} {
		if got := role(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestProvidersOfTVApps(t *testing.T) {
	for app, want := range map[string]int{"com.apple.atve.amazon.appletv": 350, "com.amazon.amazonvideo.livingroom": 119, "com.univision.prendetv": 457} {
		if !slices.Contains(ProvidersOf(app), want) {
			t.Errorf("%s = %v, want %d", app, ProvidersOf(app), want)
		}
	}
}

// IMDb failing is not IMDb having nothing: it is asked again.
func TestIMDbFailureIsNotKept(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 1 {
			http.Error(w, "busy", 503)
			return
		}
		w.Write([]byte(`{"d":[{"id":"tt1","l":"X"}]}`))
	}))
	defer srv.Close()
	m := &IMDb{BaseURL: srv.URL}
	if _, err := m.suggest(context.Background(), "x"); err == nil {
		t.Fatal("no error")
	}
	if r, err := m.suggest(context.Background(), "x"); err != nil || len(r) != 1 {
		t.Fatalf("%v %v", r, err)
	}
}

// Answers that expired leave the memory.
func TestTMDBForgetsWhatExpired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) }))
	defer srv.Close()
	c := &TMDB{Key: "k", BaseURL: srv.URL, CacheTTL: 20 * time.Millisecond}
	var v any
	for _, p := range []string{"/a", "/b", "/c"} {
		if err := c.get(context.Background(), p, nil, &v); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(30 * time.Millisecond)
	if err := c.get(context.Background(), "/d", nil, &v); err != nil || len(c.cache) != 1 {
		t.Fatalf("%d kept, %v", len(c.cache), err)
	}
}
