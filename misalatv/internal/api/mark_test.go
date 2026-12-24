package api

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The mark: nothing, then a title nobody named, then something playing over it.
func TestMark(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	st, err := store.Open(ctx, t.TempDir()+"/m.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &API{Store: st}
	want := func(what string) {
		t.Helper()
		if got, err := a.Mark(ctx); err != nil || got != what {
			t.Errorf("%q (%v), want %q", got, err, what)
		}
	}
	want(MarkRest)
	dev, err := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	if err != nil {
		t.Fatal(err)
	}
	play := func(d time.Duration) *model.Session {
		s, err := st.StartSession(ctx, dev, model.App{ID: "com.netflix.ninja", Name: "Netflix"}, "", now.Add(-d))
		if err != nil {
			t.Fatal(err)
		}
		st.Touch(ctx, s.ID, now, d, true)
		return s
	}
	short := play(2 * time.Minute)
	want(MarkOn)
	st.CloseSession(ctx, short.ID, time.Minute, time.Minute)
	want(MarkRest) // too short to matter
	long := play(20 * time.Minute)
	st.CloseSession(ctx, long.ID, time.Minute, time.Minute)
	want(MarkAsk)
	play(3 * time.Minute)
	want(MarkOn)
}

func TestNeedsYou(t *testing.T) {
	item := func(guess bool, status string) []Item {
		return []Item{{Guessed: guess, Deliveries: map[string]Delivery{"trakt": {Status: status}}}}
	}
	for name, c := range map[string]struct {
		s    Session
		want bool
	}{
		"sent":             {Session{Items: item(false, "sent")}, false},
		"a guess":          {Session{Items: item(true, "pending")}, true},
		"a failed send":    {Session{Items: item(false, "error")}, true},
		"not listed yet":   {Session{Items: item(false, "not_found")}, false},
		"hidden":           {Session{Hidden: "ignored", Items: item(false, "error")}, false},
		"no title":         {Session{PlayedSecs: 900}, true},
		"no title, short":  {Session{PlayedSecs: 60}, false},
		"no title, on now": {Session{Open: true, PlayedSecs: 900}, false},
	} {
		if got := needsYou(c.s); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
