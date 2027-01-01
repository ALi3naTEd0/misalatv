package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/config"
)

// Devices linked at the same time all stay, in memory and in the file.
func TestDevicesAddedAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	s := &Server{Config: &config.Config{}, ConfigPath: path}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.addToConfig(config.Device{Kind: "browser", Name: fmt.Sprintf("B%d", i), Host: fmt.Sprintf("h%d", i)}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	cfg, err := config.Load(path)
	if err != nil || len(cfg.Devices) != 20 || len(s.Config.Devices) != 20 {
		t.Fatalf("file %d, memory %d, %v", len(cfg.Devices), len(s.Config.Devices), err)
	}
	no := errors.New("no")
	if err := s.changeDevices(func(d []config.Device) ([]config.Device, error) { d[0].Name = "changed"; return d, no }); !errors.Is(err, no) || s.Config.Devices[0].Name == "changed" {
		t.Fatal("a refused change stayed")
	}
	if got := freeName([]config.Device{{Name: "TV"}, {Name: "tv 2"}}, "tv"); got != "tv 3" {
		t.Fatal(got)
	}
}

// Another Plex server at a server's home address is not it: it would get
// that server's token.
func TestPlexReachableIsThatServer(t *testing.T) {
	srv := func(id string) *httptest.Server {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"MediaContainer":{"machineIdentifier":%q}}`, id)
		}))
		t.Cleanup(h.Close)
		return h
	}
	other, friend := srv("mine"), srv("friend")
	got := plexReachable(context.Background(), "friend", []plexConnection{{URI: other.URL, Local: true}, {URI: friend.URL}})
	if got != friend.URL {
		t.Fatalf("got %q", got)
	}
}
