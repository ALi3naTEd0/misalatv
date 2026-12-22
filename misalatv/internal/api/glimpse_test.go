package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// HBO Max went on by itself to a show you never watched, for 10 seconds: it
// stays in the history, and says nothing of what you watch (2026-12-22).
func TestAnAutoplayedPeekIsNotInUpNext(t *testing.T) {
	a, st, _ := rig(t)
	ctx := context.Background()
	now := a.now()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	peek, err := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", now.Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`
	watch := func(d time.Duration) (up []UpNext, seen bool) {
		t.Helper()
		if err := st.Touch(ctx, peek.ID, now, d, true); err != nil {
			t.Fatal(err)
		}
		json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
		var eps []Episode
		json.Unmarshal(do(a, "GET", "/api/v1/shows/277831/seasons/1", "").Body.Bytes(), &eps)
		return up, len(eps) > 3 && eps[3].Watched
	}
	if rec := do(a, "POST", "/api/v1/sessions/2/identify", body); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if up, seen := watch(10 * time.Second); len(up) != 0 || seen {
		t.Errorf("after 10 seconds: up next %+v, watched %v", up, seen)
	}
	marked := func() bool {
		t.Helper()
		var h Sessions
		json.Unmarshal(do(a, "GET", "/api/v1/history", "").Body.Bytes(), &h)
		for _, s := range h.Sessions {
			if s.ID == peek.ID && len(s.Items) == 1 {
				return s.Items[0].Peek
			}
		}
		t.Fatalf("not in the history: %+v", h)
		return false
	}
	if !marked() {
		t.Error("the history does not mark it as a peek")
	}
	// you do watch it: it counts
	if up, seen := watch(20 * time.Minute); len(up) != 1 || !seen {
		t.Errorf("after 20 minutes: up next %+v, watched %v", up, seen)
	}
	if marked() {
		t.Error("still a peek after 20 minutes")
	}
}
