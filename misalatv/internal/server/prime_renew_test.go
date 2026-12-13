package server

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// Amazon's sign-in page once only renews the session: it is kept and read
// again. Twice in a row, with no good read between, is a sign-out.
func TestOneSignInPageIsARenewal(t *testing.T) {
	dir := t.TempDir()
	path := prime.SessionPath(dir)
	now := time.Now()
	if err := (&prime.Saved{Cookies: map[string]string{"at-main-av": "x"}, SavedAt: now, ConnectedAt: now}).Save(path); err != nil {
		t.Fatal(err)
	}
	s := &Server{DataDir: dir, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s.primeClient()
	kept := func(when string) {
		t.Helper()
		if !s.primeAllowed() || s.primeSignedOut() || !s.primeRefused() {
			t.Errorf("%s: given up", when)
		}
		if sv, _ := prime.LoadSaved(path); !sv.SignedOutAt.IsZero() {
			t.Errorf("%s: saved as signed out", when)
		}
	}
	s.primeNote(prime.ErrSignedOut)
	kept("first sign-in page")
	s.primeNote(nil) // read with the renewed tokens
	s.primeNote(prime.ErrSignedOut)
	kept("a later renewal")
	s.primeNote(prime.ErrSignedOut)
	if s.primeAllowed() || !s.primeSignedOut() || !errors.Is(s.pv.err, prime.ErrSignedOut) {
		t.Error("twice in a row is not a sign-out")
	}
	if sv, _ := prime.LoadSaved(path); sv.SignedOutAt.IsZero() {
		t.Error("sign-out not saved")
	}
}
