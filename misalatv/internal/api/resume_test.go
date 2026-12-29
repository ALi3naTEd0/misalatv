package api

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// An episode left halfway comes before the next one, until it is watched.
func TestUpNextResumesAnUnfinishedEpisode(t *testing.T) {
	a, st, _ := rig(t)
	ctx := context.Background()
	now := a.now()
	var n int64
	watch := func(kind string, ago, played time.Duration, pos *time.Duration) {
		t.Helper()
		dev, _ := st.EnsureDevice(ctx, store.LocalUserID, kind, "Box", "")
		s, err := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", now.Add(-ago))
		if err != nil {
			t.Fatal(err)
		}
		n = s.ID
		if pos != nil {
			if err := st.SetPosition(ctx, s.ID, *pos); err != nil {
				t.Fatal(err)
			}
		}
		st.Touch(ctx, s.ID, now.Add(-ago+played), played, true)
		st.CloseSession(ctx, s.ID, time.Minute, 0)
	}
	next := func() UpNext {
		t.Helper()
		var up []UpNext
		json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
		if len(up) != 1 {
			t.Fatalf("up next %+v", up)
		}
		return up[0]
	}
	identify := func(ep string) {
		t.Helper()
		if rec := do(a, "POST", "/api/v1/sessions/"+strconv.FormatInt(n, 10)+"/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[`+ep+`]}`); rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	}
	at := func(m int) *time.Duration { d := time.Duration(m) * time.Minute; return &d }

	// 58 min long, left at minute 29
	watch("androidtv", 50*time.Minute, 10*time.Minute, at(29))
	identify("3")
	if u := next(); u.Episode != 3 || u.Progress != 0.5 || u.Left != 29 {
		t.Errorf("left halfway: %+v", u)
	}
	// hidden, neither it nor the next one shows
	do(a, "POST", "/api/v1/upnext/277831/hide", `{"season":1,"episode":3}`)
	if b := do(a, "GET", "/api/v1/upnext", "").Body.String(); b != "[]\n" && b != "[]" {
		t.Errorf("hidden: %s", b)
	}
	// the rest of it, later
	watch("androidtv", 30*time.Minute, 25*time.Minute, at(56))
	identify("3")
	if u := next(); u.Episode != 4 || u.Progress != 0 {
		t.Errorf("finished in two parts: %+v", u)
	}
	// opened again for a moment, right after finishing it
	watch("androidtv", 4*time.Minute, 3*time.Minute, at(20))
	identify("3")
	if u := next(); u.Episode != 4 {
		t.Errorf("a look back: %+v", u)
	}
}

// With no position the time played says it, and a library's plays are whole.
func TestUpNextUnfinishedByTimePlayed(t *testing.T) {
	for _, c := range []struct {
		kind    string
		episode int
	}{{"browser", 2}, {"plex", 3}} {
		a, st, _ := rig(t)
		ctx := context.Background()
		dev, _ := st.EnsureDevice(ctx, store.LocalUserID, c.kind, "X", "")
		s, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", a.now().Add(-40*time.Minute))
		st.Touch(ctx, s.ID, a.now().Add(-20*time.Minute), 20*time.Minute, true)
		st.CloseSession(ctx, s.ID, time.Minute, 0)
		do(a, "POST", "/api/v1/sessions/"+strconv.FormatInt(s.ID, 10)+"/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[2]}`)
		var up []UpNext
		json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
		if len(up) != 1 || up[0].Episode != c.episode {
			t.Errorf("%s: %+v", c.kind, up)
		}
	}
}
