package server

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestAutoIdentifySession(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dev, err := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "box", "box")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Config: &config.Config{}, Store: st, DataDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ident: &identify.Identifier{Catalog: catalog{}, Aliases: st}}
	start := func(app, title string, h model.Hint) int64 {
		sess, err := st.StartSession(ctx, dev, model.App{ID: app, Name: app}, title, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetHint(ctx, sess.ID, h); err != nil {
			t.Fatal(err)
		}
		st.CloseSession(ctx, sess.ID, 0, 0)
		return sess.ID
	}

	// An app that says what plays: TMDB, at once.
	id := start("com.hbo.hbonow", "Ozark", model.Hint{Title: "Ozark", Season: 1, Episode: 2})
	res, err := s.AutoIdentifySession(ctx, id)
	if err != nil || !res.Identified {
		t.Fatalf("hbo %+v %v", res, err)
	}
	// Nothing TMDB is sure of: say so.
	id = start("com.hbo.hbonow", "Nothing", model.Hint{Title: "Nothing Like It"})
	if res, err = s.AutoIdentifySession(ctx, id); err != nil || res.Identified || !strings.Contains(res.Message, "Nothing Like It") {
		t.Errorf("unsure %+v %v", res, err)
	}
	// Prime Video and Netflix, not connected: say how.
	id = start("com.amazon.amazonvideo.livingroom", "x", model.Hint{Title: "Prime Video"})
	if res, _ = s.AutoIdentifySession(ctx, id); res.Identified || !strings.Contains(res.Message, "not connected") {
		t.Errorf("prime %+v", res)
	}
	id = start("com.netflix.ninja", "x", model.Hint{Title: "Netflix"})
	if res, _ = s.AutoIdentifySession(ctx, id); res.Identified || !strings.Contains(res.Message, "not connected") {
		t.Errorf("netflix %+v", res)
	}
}

func TestPrimeKickNeverBlocks(t *testing.T) {
	s := &Server{}
	s.primeKick()
	s.primeKick() // a second ask while the first waits is dropped
	if len(s.primeKicks()) != 1 {
		t.Errorf("kicks %d", len(s.primeKicks()))
	}
}
