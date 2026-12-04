package server

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A Prime session that ended well before the last read of the history and is
// still unidentified counts as missing from the profile; one that just ended
// or barely played does not.
func TestPrimeUnmatched(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	app := model.App{ID: "com.amazon.amazonvideo.livingroom", Name: "Prime Video"}
	now := time.Now()
	add := func(start time.Time, played time.Duration) {
		s, err := st.StartSession(ctx, dev, app, "", start)
		if err != nil {
			t.Fatal(err)
		}
		st.Touch(ctx, s.ID, start.Add(played), played, true)
		st.CloseSession(ctx, s.ID, time.Minute, time.Minute)
	}
	add(now.Add(-2*time.Hour), 40*time.Minute)    // missing from the profile
	add(now.Add(-90*time.Minute), 2*time.Minute)  // too short to count
	add(now.Add(-20*time.Minute), 15*time.Minute) // ended 5 min before the read
	s := &Server{Store: st}
	if n := s.primeUnmatched(ctx, now); n != 1 {
		t.Errorf("unmatched %d, want 1", n)
	}
	if n := s.primeUnmatched(ctx, time.Time{}); n != 0 {
		t.Errorf("never read: %d", n)
	}
}
