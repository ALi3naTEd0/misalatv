package server

import (
	"context"
	"errors"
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

// Looking at Settings after a restart does not ask Amazon: the session's
// history opened when it was connected.
func TestPrimeStatusDoesNotRead(t *testing.T) {
	s, dir := setupServer(t)
	s.DataDir = dir
	now := time.Now().Add(-time.Hour)
	if err := (&prime.Saved{Cookies: map[string]string{"at-main-av": "x"}, SavedAt: now, ConnectedAt: now, LastRead: now,
		Profile: "Ana", Profiles: []string{"Ana"}}).Save(prime.SessionPath(dir)); err != nil {
		t.Fatal(err)
	}
	s.primeClient().Cookies = func() (map[string]string, error) {
		t.Error("Settings read Prime Video")
		return nil, errors.New("not in a test")
	}
	if st := s.PrimeStatus(context.Background()); !st.Works || st.Error != "" || st.Reading != "Ana" {
		t.Errorf("%+v", st)
	}
	s.primeNote(prime.ErrSignedOut)
	if st := s.PrimeStatus(context.Background()); st.Works || !st.Resting {
		t.Errorf("signed out: %+v", st)
	}
}

// No window for a viewing whose name is already known, nor soon after
// another window, even when MiSalaTV restarted in between.
func TestPrimeWindowRests(t *testing.T) {
	s, dir := setupServer(t)
	s.DataDir = dir
	ctx, now := context.Background(), time.Now()
	if err := (&prime.Saved{Cookies: map[string]string{"at-main-av": "x"}, SavedAt: now, ConnectedAt: now}).Save(prime.SessionPath(dir)); err != nil {
		t.Fatal(err)
	}
	s.primeClient()
	s.primeNote(prime.ErrSignedOut)
	dev, _ := s.Store.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	play := func() *model.Session {
		sess, err := s.Store.StartSession(ctx, dev, model.App{ID: prime.Apps[0], Name: "Prime Video"}, "", now.Add(-10*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		s.Store.Touch(ctx, sess.ID, now, 10*time.Minute, true)
		s.Store.CloseSession(ctx, sess.ID, time.Minute, time.Minute)
		return sess
	}
	if err := s.Store.SetName(ctx, play().ID, "Christmas Killers", ""); err != nil {
		t.Fatal(err)
	}
	if s.primeReopen(ctx, now) {
		t.Error("opens for a viewing already named")
	}
	s.primeRest(primeReopenGap)
	play()
	if s.primeReopen(ctx, now) {
		t.Error("opens soon after another window")
	}
	s.pv = primeState{} // a restart
	s.primeClient()
	if !s.primeOut() || s.primeReopen(ctx, now) {
		t.Error("a restart forgets the last window")
	}
	if !s.primeReopen(ctx, now.Add(primeReopenGap+time.Minute)) {
		t.Error("never opens again")
	}
}
