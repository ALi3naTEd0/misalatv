package server

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// After Amazon's sign-in page MiSalaTV tries to get the session back three
// times, spaced out, and only then says you have to connect.
func TestPrimeComesBackByItself(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	if err := (&prime.Saved{Cookies: map[string]string{"at-main-av": "x"}, SavedAt: now, ConnectedAt: now}).Save(prime.SessionPath(dir)); err != nil {
		t.Fatal(err)
	}
	s := &Server{DataDir: dir, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s.primeClient()
	s.primeNote(prime.ErrSignedOut)
	if s.primeAllowed() {
		t.Error("still reads with it")
	}
	for i, d := range primeRetries {
		s.pv.signedOut = time.Now().Add(-d + time.Minute)
		if s.primeSignedOut() {
			t.Errorf("try %d too soon", i+1)
		}
		if !s.primeRefused() {
			t.Errorf("try %d: asks you to connect while some try is left", i+1)
		}
		s.pv.signedOut = time.Now().Add(-d - time.Second)
		if !s.primeSignedOut() {
			t.Errorf("try %d not made", i+1)
		}
		s.pv.tries++
	}
	s.pv.signedOut = time.Now().Add(-24 * time.Hour)
	if s.primeSignedOut() || s.primeRefused() {
		t.Error("goes on after the last try")
	}
	if !strings.Contains(friendlyPrime(s.pv.err), "connect Prime Video again") {
		t.Error("does not ask to connect in the end")
	}
}
