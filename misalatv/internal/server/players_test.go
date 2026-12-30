package server

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/players"
)

// Without TMDB only what is named as films and episodes are is recorded:
// it waits for you, and a home video never does.
func TestRecognizeFile(t *testing.T) {
	s := &Server{Config: &config.Config{}, DataDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, c := range []struct {
		file, title string
		length      time.Duration
		want        string
	}{
		{"/m/Heat.1995.1080p.BluRay.mkv", "", 170 * time.Minute, "Heat (1995)"},
		{"/m/Heat.1995.1080p.BluRay.mkv", "", time.Minute, ""}, // a sample
		{"/m/Dark.S02E03.mkv", "GRP", 55 * time.Minute, "Dark S02E03"},
		{"/m/VID_20251224.mp4", "", 40 * time.Minute, ""},
		{"/m/boda de Ana 2024.mp4", "", 90 * time.Minute, ""},
		{"/m/xyz123.mkv", "Dark S02E03", 55 * time.Minute, "Dark S02E03"},
	} {
		h, ok, err := s.recognizeFile(context.Background(), players.Play{App: players.VLC, File: c.file, Title: c.title, Length: c.length})
		if err != nil || ok != (c.want != "") || h.Title != c.want {
			t.Errorf("%s: %q %v %v, want %q", c.file, h.Title, ok, err, c.want)
		}
	}
}

func TestFileItemOnlyForPlayers(t *testing.T) {
	s := &Server{Config: &config.Config{}}
	s.exactSeen("/m/Heat.mkv", model.Identity{Kind: model.KindMovie, TMDB: 949, Title: "Heat"})
	sess := &model.Session{App: players.MPV, MediaID: "/m/Heat.mkv"}
	if it := s.jellyfinItem(context.Background(), sess); it == nil || it.TMDB != 949 {
		t.Fatalf("%+v", it)
	}
	sess.App = model.App{ID: "com.netflix.ninja"}
	if it := s.jellyfinItem(context.Background(), sess); it != nil {
		t.Fatalf("%+v", it)
	}
}
