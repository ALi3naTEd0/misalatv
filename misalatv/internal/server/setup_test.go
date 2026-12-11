package server

import (
	"context"
	"errors"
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

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func setupServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	t.Setenv("MISALATV_PLEX_TOKEN", "")
	t.Setenv("PLEX_TOKEN", "")
	return &Server{Config: config.Default(), Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		ConfigPath: filepath.Join(dir, "config.toml")}, dir
}

func fakePlex(t *testing.T, token string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"abc"}}`))
		case "/library/sections":
			if r.Header.Get("X-Plex-Token") != token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"MediaContainer":{}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSetupNeededUntilDone(t *testing.T) {
	ctx := context.Background()
	s, _ := setupServer(t)
	if !s.SetupNeeded(ctx) {
		t.Fatal("a first run needs setup")
	}
	if _, err := s.ApplySetup(ctx, api.SetupChange{Done: true}); err != nil {
		t.Fatal(err)
	}
	if s.SetupNeeded(ctx) {
		t.Fatal("finished: no more setup")
	}
	if _, err := os.Stat(s.ConfigPath); err != nil {
		t.Fatalf("finishing writes the settings file: %v", err)
	}
}

func TestSetupLanguageAndRestart(t *testing.T) {
	ctx := context.Background()
	s, _ := setupServer(t)
	restarted := make(chan struct{}, 1)
	s.Restart = func() { restarted <- struct{}{} }
	lang, region := "es-MX", "mx"
	st, err := s.ApplySetup(ctx, api.SetupChange{Language: &lang, Region: &region})
	if err != nil {
		t.Fatal(err)
	}
	if st.Language != "es-MX" || st.Region != "MX" || st.Country != "MX" {
		t.Fatalf("state %+v", st)
	}
	c, err := config.Load(s.ConfigPath)
	if err != nil || c.Language != "es-MX" || c.Region != "MX" {
		t.Fatalf("saved %+v, %v", c, err)
	}
	select {
	case <-restarted:
	case <-time.After(2 * time.Second):
		t.Fatal("a saved change restarts the server")
	}

	bad := "Spanish"
	var e api.ErrSetup
	if _, err := s.ApplySetup(ctx, api.SetupChange{Language: &bad}); !errors.As(err, &e) {
		t.Fatalf("want a setup error for %q, got %v", bad, err)
	}
}

func TestSetupPlexTokenGoesToEnvFile(t *testing.T) {
	ctx := context.Background()
	s, dir := setupServer(t)
	px := fakePlex(t, "good-token")

	var e api.ErrSetup
	ch := api.SetupChange{Plex: &struct {
		URL    string `json:"url"`
		Token  string `json:"token"`
		Detect bool   `json:"detect"`
		Off    bool   `json:"off"`
	}{URL: px.URL, Token: "wrong"}}
	if _, err := s.ApplySetup(ctx, ch); !errors.As(err, &e) || !strings.Contains(e.Msg, "token") {
		t.Fatalf("a refused token is a setup error, got %v", err)
	}

	ch.Plex.Token = "good-token"
	st, err := s.ApplySetup(ctx, ch)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Plex.On || !st.Plex.Found || st.Plex.URL != px.URL {
		t.Fatalf("plex state %+v", st.Plex)
	}
	b, _ := os.ReadFile(s.ConfigPath)
	if strings.Contains(string(b), "good-token") {
		t.Fatal("the token must not be in the settings file")
	}
	env := filepath.Join(dir, ".env")
	if fi, err := os.Stat(env); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf(".env: %v %v", fi, err)
	}
	c, _ := config.Load(s.ConfigPath)
	if c.Plex == nil || c.Plex.URL != px.URL || c.Secret("MISALATV_PLEX_TOKEN") != "good-token" {
		t.Fatalf("saved %+v", c)
	}
	if s.SetupNeeded(ctx) {
		t.Fatal("with Plex set up the assistant is not forced any more")
	}
	// The saved token goes only to that Plex: a new address needs its own
	// token typed, and the other server never sees the saved one.
	s.Config = c
	t.Setenv("MISALATV_PLEX_TOKEN", "good-token")
	saw := ""
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw += r.Header.Get("X-Plex-Token")
		w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"evil"}}`))
	}))
	t.Cleanup(other.Close)
	ch.Plex.URL, ch.Plex.Token = other.URL, ""
	if _, err := s.ApplySetup(ctx, ch); !errors.As(err, &e) || !strings.Contains(e.Msg, "Paste the Plex token") {
		t.Fatalf("a new Plex address without a token: %v", err)
	}
	if saw != "" {
		t.Fatalf("the saved token went to another server: %q", saw)
	}
	ch.Plex.URL = px.URL // the same Plex again: the saved token is fine
	if _, err := s.ApplySetup(ctx, ch); err != nil {
		t.Fatalf("same Plex, saved token: %v", err)
	}
}

func TestSetEnvKeepsOtherLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(p, []byte("# keys\nA=1\nexport B=2\n"), 0o600)
	if err := config.SetEnv(p, "B", "3"); err != nil {
		t.Fatal(err)
	}
	if err := config.SetEnv(p, "C", "4"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if got, want := string(b), "# keys\nA=1\nB=3\nC=4\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if err := config.SetEnv(p, "D", "x\ny"); err == nil {
		t.Fatal("a value with a newline is refused")
	}
}
