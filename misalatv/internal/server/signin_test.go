package server

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestSignedInTurnsTheServiceOnAndSignOutOff(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	path := filepath.Join(dir, "config.toml")
	s := &Server{Config: &config.Config{Dir: dir, ReadOnly: true}, Store: st,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), ConfigPath: path}

	if err := s.signedIn(ctx, &auth.Token{Service: "simkl", ClientID: "SID", AccessToken: "x", Account: "Ed"}); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(saved.Sinks, "simkl") || saved.ReadOnly {
		t.Fatalf("simkl on and sending: %+v", saved)
	}
	sk := s.SetupState(ctx).Simkl
	if !sk.On || !sk.Own || sk.Account != "Ed" || sk.Via != "misala.tv" {
		t.Fatalf("state %+v", sk)
	}

	if err := s.SignOut(ctx, "simkl"); err != nil {
		t.Fatal(err)
	}
	if tok, _ := auth.Load(dir, "simkl"); tok != nil {
		t.Fatal("the sign-in is forgotten")
	}
	if saved, _ := config.Load(path); slices.Contains(saved.Sinks, "simkl") {
		t.Fatal("simkl off")
	}
}
