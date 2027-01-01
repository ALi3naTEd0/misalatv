package prime

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// The reader, the window and the dashboard change the session file at the
// same time: no change may undo another.
func TestSessionFileChangesAtOnce(t *testing.T) {
	for range 20 {
		path := filepath.Join(t.TempDir(), "prime-session.json")
		if err := (&Saved{Cookies: map[string]string{"at-main-av": "x"}}).Save(path); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Round(0)
		var wg sync.WaitGroup
		for _, f := range []func(){
			func() { SetRenewSite(path, "amazon.com") },
			func() { SetSignedOut(path, at) },
			func() { SetReopenAfter(path, at) },
			func() { SetWait(path, at, 3) },
			func() { _ = Confirm(path) },
		} {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
		s, err := LoadSaved(path)
		if err != nil || s.RenewSite != "amazon.com" || !s.SignedOutAt.Equal(at) || !s.ReopenAfter.Equal(at) || s.Refusals != 3 || !s.Confirmed {
			t.Fatalf("lost a change: %+v %v", s, err)
		}
	}
	if Confirm(filepath.Join(t.TempDir(), "none.json")) == nil {
		t.Fatal("no session, no error")
	}
}
