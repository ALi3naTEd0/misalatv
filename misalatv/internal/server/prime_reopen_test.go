package server

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The window opens by itself only while Amazon has ended the session and a
// viewing waits for its title: once for each viewing, and not for a day
// after Amazon asked to sign in.
func TestPrimeReopens(t *testing.T) {
	s, dir := setupServer(t)
	s.DataDir = dir
	ctx, now := context.Background(), time.Now()
	if err := (&prime.Saved{Cookies: map[string]string{"at-main-av": "x"}, SavedAt: now, ConnectedAt: now}).Save(prime.SessionPath(dir)); err != nil {
		t.Fatal(err)
	}
	s.primeClient()
	dev, _ := s.Store.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	play := func(d time.Duration) {
		start := now.Add(-d)
		sess, err := s.Store.StartSession(ctx, dev, model.App{ID: prime.Apps[0], Name: "Prime Video"}, "", start)
		if err != nil {
			t.Fatal(err)
		}
		s.Store.Touch(ctx, sess.ID, now, d, true)
		s.Store.CloseSession(ctx, sess.ID, time.Minute, time.Minute)
	}
	play(20 * time.Minute)
	if s.primeReopen(ctx, now) {
		t.Error("opens while the session works")
	}
	s.primeNote(prime.ErrSignedOut)
	if st := s.PrimeStatus(ctx); !st.Resting || st.Error != "" {
		t.Errorf("asks you to connect: %+v", st)
	}
	if !s.primeReopen(ctx, now) {
		t.Error("does not open for a viewing that waits")
	}
	if s.primeReopen(ctx, now) {
		t.Error("opens twice for one viewing")
	}
	play(30 * time.Second)
	if s.primeReopen(ctx, now) {
		t.Error("opens for one that barely played")
	}
	play(5 * time.Minute)
	s.pv.reopenAfter = now.Add(primeAskedToSign)
	if s.primeReopen(ctx, now) {
		t.Error("opens again after Amazon asked to sign in")
	}
	if st := s.PrimeStatus(ctx); st.Resting || st.Error == "" {
		t.Errorf("does not ask you to connect: %+v", st)
	}
	if !s.primeReopen(ctx, now.Add(primeAskedToSign+time.Minute)) {
		t.Error("never opens again")
	}
}

func TestPrimeDoesNotReopenForNothing(t *testing.T) {
	s, dir := setupServer(t)
	s.DataDir = dir
	s.primeNote(prime.ErrSignedOut)
	if s.primeReopen(context.Background(), time.Now()) {
		t.Error("opens with nothing waiting")
	}
}
