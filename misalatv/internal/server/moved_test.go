package server

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestDeviceMovedIsSaved(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cfg := &config.Config{Devices: []config.Device{
		{Kind: "androidtv", Name: "Mi Box", Host: "192.168.1.117"},
		{Kind: "androidtv", Name: "Bedroom", Host: "192.168.1.220"},
	}}
	path := filepath.Join(dir, "config.toml")
	s := &Server{Config: cfg, Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), ConfigPath: path}
	if _, err := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "192.168.1.117"); err != nil {
		t.Fatal(err)
	}

	if !s.otherDevice("Mi Box", "192.168.1.220") || s.otherDevice("Mi Box", "192.168.1.117") {
		t.Fatal("a device must not take another one's address")
	}
	s.deviceMoved("androidtv", "Mi Box", "192.168.1.140:5555", "ABC123")

	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if d := saved.Devices[0]; d.Host != "192.168.1.140:5555" || d.ID != "ABC123" || saved.Devices[1].Host != "192.168.1.220" {
		t.Fatalf("saved %+v", saved.Devices)
	}
}
