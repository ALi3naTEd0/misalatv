package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type fakePusher struct {
	linked bool
	sent   [][]cloud.Notice
	gone   []string
}

func (f *fakePusher) Push(_ context.Context, tokens []string, n []cloud.Notice) ([]string, error) {
	f.sent = append(f.sent, n)
	return f.gone, nil
}
func (f *fakePusher) State(context.Context) cloud.State {
	if f.linked {
		return cloud.State{State: "linked"}
	}
	return cloud.State{State: "off"}
}

// The phone's notices: nothing the first time (it only learns), then each
// new ask and each show back in Up next once, but not a show you are
// watching right now; a token Firebase says is gone is forgotten.
func TestPushNotices(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	now := time.Now()
	up := `[]`
	upNext := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(up)) })
	p := &fakePusher{}
	_ = s.Store.SetSetting(ctx, store.LocalUserID, pushTokenKey+"Galaxy", "tok-aaaaaaaaaaaaaaaaaaaaaaaa")

	s.pushOnce(ctx, p, rm, upNext, true, now)
	if len(p.sent) != 0 {
		t.Fatal("sent while not linked")
	}
	p.linked = true
	rm.mu.Lock()
	rm.pending["a1"] = &PairRequest{ID: "a1", Code: "1234", Name: "Laptop", state: "waiting", At: now}
	rm.mu.Unlock()
	s.pushOnce(ctx, p, rm, upNext, false, now) // first: learns the asks
	if len(p.sent) != 0 {
		t.Fatalf("first time sent %v", p.sent)
	}
	up = `[{"tmdb":9,"title":"Old","season":1,"episode":2,"last_at":"2026-01-01T00:00:00Z"}]`
	s.pushOnce(ctx, p, rm, upNext, true, now) // Up next's first read: learns it too
	if len(p.sent) != 0 {
		t.Fatalf("first time sent %v", p.sent)
	}
	rm.mu.Lock()
	rm.pending["a2"] = &PairRequest{ID: "a2", Code: "5678", Name: "Tablet", state: "waiting", At: now}
	rm.mu.Unlock()
	old := now.Add(-48 * time.Hour).Format(time.RFC3339)
	up = `[{"tmdb":1,"title":"Show","season":2,"episode":3,"episode_title":"Ep","service":{"name":"Netflix"},"last_at":"` + old + `"},
	       {"tmdb":2,"title":"Watching","season":1,"episode":5,"last_at":"` + now.Format(time.RFC3339) + `"},
	       {"tmdb":3,"title":"Halfway","season":1,"episode":4,"progress":0.4,"last_at":"` + old + `"}]`
	s.pushOnce(ctx, p, rm, upNext, true, now)
	if len(p.sent) != 1 || len(p.sent[0]) != 2 {
		t.Fatalf("sent %v", p.sent)
	}
	if n := p.sent[0][0]; n.Kind != "ask" || n.ID != "a2" || n.Title != "Tablet wants to come in" {
		t.Errorf("ask %+v", n)
	}
	if n := p.sent[0][1]; n.Kind != "episode" || n.ID != "1:2:3" || n.Text != "S2 E3 · Ep, on Netflix" {
		t.Errorf("episode %+v", n)
	}
	p.gone = []string{"tok-aaaaaaaaaaaaaaaaaaaaaaaa"}
	s.pushOnce(ctx, p, rm, upNext, true, now) // nothing new
	if len(p.sent) != 1 {
		t.Fatalf("sent again %v", p.sent[1:])
	}
	rm.mu.Lock()
	rm.pending["a3"] = &PairRequest{ID: "a3", Code: "9999", Name: "Phone", state: "waiting", At: now}
	rm.mu.Unlock()
	s.pushOnce(ctx, p, rm, upNext, false, now)
	if len(p.sent) != 2 || len(s.pushTokens(ctx)) != 0 {
		t.Fatalf("sent %d, tokens %v", len(p.sent), s.pushTokens(ctx))
	}
}

// New seasons of what you watched: the first read learns, but tells of what
// is just out; each is told once, even when a read misses it; not what Up
// next has, nor what is still to come.
func TestPushNews(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	code, body := 503, ``
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/api/v1/news?for=notice" {
			t.Errorf("asked %s", r.URL)
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	})
	seen := pushSeen{Shows: map[string]bool{"4:2:1": true}}
	ask := func() []cloud.Notice {
		next := seen
		out := newsNotices(context.Background(), h, seen, &next, now)
		seen = next
		return out
	}
	if out := ask(); len(out) != 0 || seen.NewsRead {
		t.Fatalf("not read yet: %v", out)
	}
	code = 200
	first := `{"tmdb":1,"title":"Idaho","season":2,"episode":1,"air_date":"2026-12-28","service":{"name":"Prime Video"}},
		{"tmdb":2,"title":"Weeks ago","season":3,"episode":1,"air_date":"2026-12-20"},
		{"tmdb":3,"title":"Soon","season":2,"episode":1,"air_date":"2027-01-05","upcoming":true},
		{"tmdb":4,"title":"In Up next","season":2,"episode":1,"air_date":"2026-12-28"}`
	body = "[" + first + "]"
	if out := ask(); len(out) != 1 || out[0].ID != "1:2:1" || out[0].Title != "New: Idaho" || out[0].Text != "Season 2 is out, on Prime Video" {
		t.Fatalf("%+v", out)
	}
	// the day of a premiere, from the morning on, and once
	body = `[{"tmdb":7,"title":"Today","season":2,"episode":1,"air_date":"2026-12-28","upcoming":true}]`
	now = now.Add(-5 * time.Hour)
	if out := ask(); len(out) != 0 {
		t.Fatalf("told at 7: %+v", out)
	}
	now = now.Add(5 * time.Hour)
	if out := ask(); len(out) != 1 || out[0].Text != "Season 2 starts today" {
		t.Fatalf("%+v", out)
	}
	body = `[{"tmdb":7,"title":"Today","season":2,"episode":1,"air_date":"2026-12-28"}]`
	if out := ask(); len(out) != 0 {
		t.Fatalf("told twice: %+v", out)
	}
	body = "[]"
	ask()
	body = "[" + first + `,{"tmdb":5,"title":"Later","season":1,"episode":4,"episode_title":"Four","air_date":"2026-12-22"},
		{"tmdb":6,"title":"Old","season":2,"episode":1,"air_date":"2026-11-30"}]`
	if out := ask(); len(out) != 1 || out[0].Text != "S1 E4 · Four" {
		t.Fatalf("%+v", out)
	}
}
