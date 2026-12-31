package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Notices on the phone app away from home: each linked phone gives its
// Firebase token here, and while MiSalaTV is linked to misala.tv it sends
// what the app's own 15-minute check (only at home) notifies of: a device
// waiting to come in, right away, and a show back in Up next with a new
// episode. The same IDs as the app's check, which then skips them.
const (
	appPushPath    = "/api/v1/app/push"
	pushTokenKey   = "push:token:" // + device name
	pushSeenKey    = "push:seen"   // what was already notified
	pushAskEvery   = 15 * time.Second
	pushShowsEvery = 10 * time.Minute
	// pushJustWatched: a show is new in Up next if its last episode was
	// watched longer ago than this (else you are just watching it)
	pushJustWatched = 20 * time.Hour
)

// Pusher is what sends notices (cloud.Link).
type Pusher interface {
	Push(ctx context.Context, tokens []string, notices []cloud.Notice) ([]string, error)
	State(ctx context.Context) cloud.State
}

type pushSeen struct {
	Asks  map[string]bool `json:"asks"`
	Shows map[string]bool `json:"shows"`
	// ShowsRead: Up next was read once; until then what is there is only learned
	ShowsRead bool `json:"shows_read,omitempty"`
	// News is what was new of the shows you watched, with its day; kept a
	// while, as a show can be missing from one read
	News     map[string]string `json:"news,omitempty"`
	NewsRead bool              `json:"news_read,omitempty"`
	// Queue is what moved of the titles in your queue, as last told
	Queue map[string]bool `json:"queue,omitempty"`
}

// pushTokens are the phones' tokens, by device.
func (s *Server) pushTokens(ctx context.Context) map[string]string {
	m, err := s.Store.SettingsWithPrefix(ctx, store.LocalUserID, pushTokenKey)
	if err != nil {
		return nil
	}
	return m
}

func (s *Server) pushRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+appPushPath, func(w http.ResponseWriter, r *http.Request) {
		dev := s.phoneDevice(r)
		if dev == "" {
			http.Error(w, "this phone is not linked: link it again from the app", http.StatusUnauthorized)
			return
		}
		var b struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&b); err != nil || len(b.Token) < 20 || len(b.Token) > 400 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.Store.SetSetting(r.Context(), store.LocalUserID, pushTokenKey+dev, b.Token); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		st := "off"
		s.mu.Lock()
		p := s.pusher
		s.mu.Unlock()
		if p != nil && p.State(r.Context()).State == "linked" {
			st = "on"
		}
		// on: MiSalaTV sends the notices; the app's own check leaves them
		writeJSONResp(w, map[string]any{"push": st})
	})
}

// pushLoop sends the notices while MiSalaTV runs. upNext reads Up next
// (the API's own answer).
func (s *Server) pushLoop(ctx context.Context, wg *sync.WaitGroup, p Pusher, rm *remote, upNext http.Handler) {
	s.mu.Lock()
	s.pusher = p
	s.mu.Unlock()
	wg.Add(1)
	go func() {
		defer wg.Done()
		var showsAt time.Time
		t := time.NewTicker(pushAskEvery)
		defer t.Stop()
		for {
			now := time.Now()
			shows := now.Sub(showsAt) >= pushShowsEvery
			if shows {
				showsAt = now
			}
			s.pushOnce(ctx, p, rm, upNext, shows, now)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (s *Server) pushOnce(ctx context.Context, p Pusher, rm *remote, upNext http.Handler, shows bool, now time.Time) {
	tokens := s.pushTokens(ctx)
	if len(tokens) == 0 || p.State(ctx).State != "linked" {
		return
	}
	raw, _ := s.Store.Setting(ctx, store.LocalUserID, pushSeenKey, "")
	seeded := raw != ""
	var seen pushSeen
	_ = json.Unmarshal([]byte(raw), &seen)
	if seen.Asks == nil {
		seen.Asks = map[string]bool{}
	}
	if seen.Shows == nil {
		seen.Shows = map[string]bool{}
	}
	var out []cloud.Notice
	nowAsks := map[string]bool{}
	for _, a := range rm.waiting() {
		nowAsks[a.ID] = true
		if !seen.Asks[a.ID] {
			out = append(out, cloud.Notice{Kind: "ask", ID: a.ID, Title: a.Name + " wants to come in",
				Text: "Code " + a.Code + ". Allow it in misala.tv, if it is yours."})
		}
	}
	next := seen
	next.Asks = nowAsks
	if shows {
		rec := httptest.NewRecorder()
		upNext.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/upnext", nil))
		var up []struct {
			TMDB, Season, Episode int
			Title                 string
			EpisodeTitle          string `json:"episode_title"`
			Service               struct{ Name string }
			LastAt                time.Time `json:"last_at"`
			Progress              float64   // you left it unfinished: not news
		}
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &up) == nil {
			next.Shows, next.ShowsRead = map[string]bool{}, true
			for _, u := range up {
				key := strconv.Itoa(u.TMDB) + ":" + strconv.Itoa(u.Season) + ":" + strconv.Itoa(u.Episode)
				next.Shows[key] = true
				if !seen.ShowsRead || seen.Shows[key] || u.Progress > 0 || now.Sub(u.LastAt) < pushJustWatched {
					continue
				}
				ep := "S" + strconv.Itoa(u.Season) + " E" + strconv.Itoa(u.Episode)
				if u.EpisodeTitle != "" {
					ep += " · " + u.EpisodeTitle
				}
				if u.Service.Name != "" {
					ep += ", on " + u.Service.Name
				}
				out = append(out, cloud.Notice{Kind: "episode", ID: key, Title: "New: " + u.Title, Text: ep})
			}
		}
	}
	if shows {
		out = append(out, newsNotices(ctx, upNext, seen, &next, now)...)
		out = append(out, queueNotices(ctx, upNext, seen, &next)...)
	}
	if !seeded {
		out = nil // the first time only learns what is there
	}
	if len(out) > 10 {
		out = out[:10]
	}
	if len(out) > 0 {
		list := make([]string, 0, len(tokens))
		byToken := map[string]string{}
		for dev, tok := range tokens {
			list = append(list, tok)
			byToken[tok] = dev
		}
		gone, err := p.Push(ctx, list, out)
		if err != nil {
			s.Log.Warn("phone notices: next time", "err", err)
			return // not marked seen: tried again
		}
		for _, tok := range gone {
			_ = s.Store.DeleteSetting(ctx, store.LocalUserID, pushTokenKey+byToken[tok])
		}
		names := make([]string, len(out))
		for i, n := range out {
			names[i] = n.Title
		}
		s.Log.Info("phone notices sent", "notices", strings.Join(names, "; "), "phones", len(list)-len(gone))
	}
	if b, _ := json.Marshal(next); string(b) != raw {
		_ = s.Store.SetSetting(ctx, store.LocalUserID, pushSeenKey, string(b))
	}
}

// queueNotices are the notices for titles in your queue that left where you
// were going to watch them, or that no longer need the VPN. They go as the
// kind the phone app knows for something to watch.
func queueNotices(ctx context.Context, h http.Handler, seen pushSeen, next *pushSeen) (out []cloud.Notice) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/queue", nil))
	type place struct{ Service, Country string }
	var queue []struct {
		Kind    string
		TMDB    int
		Title   string
		Place   *place
		Gone    bool
		Instead *place
		Unknown bool
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &queue) != nil {
		return nil
	}
	name := func(p *place) string {
		if p.Country == "" {
			return p.Service
		}
		return p.Service + " (" + p.Country + ")"
	}
	next.Queue = map[string]bool{}
	for _, q := range queue {
		title := "queue:" + q.Kind + ":" + strconv.Itoa(q.TMDB) + ":"
		if q.Unknown { // not looked up this time: what was told stays told
			for k := range seen.Queue {
				if strings.HasPrefix(k, title) {
					next.Queue[k] = true
				}
			}
			continue
		}
		if q.Place == nil || (!q.Gone && q.Instead == nil) {
			continue
		}
		key, text := title+name(q.Place)+">", "No longer on "+name(q.Place)
		if q.Instead != nil {
			key += name(q.Instead)
			if q.Gone {
				text += ". Now on " + name(q.Instead)
			} else {
				text = "Now on " + name(q.Instead) + ": no VPN needed"
			}
		}
		next.Queue[key] = true
		if !seen.Queue[key] {
			out = append(out, cloud.Notice{Kind: "episode", ID: key, Title: "Your queue: " + q.Title, Text: text})
		}
	}
	return out
}

const (
	// newsFirst: the first read of the news learns what is there, and tells
	// only of what came out these last days.
	newsFirst = 2 * 24 * time.Hour
	// newsLate: something out longer ago than this is on the dashboard only
	// (Trakt back after days would tell of weeks at once).
	newsLate = 10 * 24 * time.Hour
	newsKeep = 120 * 24 * time.Hour
	newsFrom = 9 // the hour from which a premiere of today is told
)

// newsNotices are the notices for new seasons and episodes of the shows you
// watched, here or as Trakt and Simkl have them, that Up next does not have.
func newsNotices(ctx context.Context, h http.Handler, seen pushSeen, next *pushSeen, now time.Time) (out []cloud.Notice) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/news?for=notice", nil))
	var news []struct {
		TMDB, Season, Episode int
		Title                 string
		EpisodeTitle          string `json:"episode_title"`
		AirDate               string `json:"air_date"`
		Upcoming              bool
		Service               struct{ Name string }
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &news) != nil {
		return nil // not read yet: next time
	}
	next.News, next.NewsRead = map[string]string{}, true
	since := now.Add(-newsLate)
	if !seen.NewsRead {
		since = now.Add(-newsFirst)
	}
	old := now.Add(-newsKeep).Format("2006-01-02")
	for k, d := range seen.News {
		if d >= old {
			next.News[k] = d
		}
	}
	for _, n := range news {
		// TMDB has it as coming until its day is over: told that day, not
		// at midnight
		if n.Upcoming && (n.AirDate > now.Format("2006-01-02") || now.Hour() < newsFrom) {
			continue
		}
		key := strconv.Itoa(n.TMDB) + ":" + strconv.Itoa(n.Season) + ":" + strconv.Itoa(n.Episode)
		if _, was := next.News[key]; was {
			continue
		}
		next.News[key] = n.AirDate
		if next.Shows[key] || n.AirDate < since.Format("2006-01-02") {
			continue
		}
		text := "S" + strconv.Itoa(n.Season) + " E" + strconv.Itoa(n.Episode)
		if n.Episode == 1 {
			text = "Season " + strconv.Itoa(n.Season) + " is out"
			if n.Upcoming {
				text = "Season " + strconv.Itoa(n.Season) + " starts today"
			}
		} else if n.EpisodeTitle != "" {
			text += " · " + n.EpisodeTitle
		}
		if n.Service.Name != "" {
			text += ", on " + n.Service.Name
		}
		out = append(out, cloud.Notice{Kind: "episode", ID: key, Title: "New: " + n.Title, Text: text})
	}
	return out
}
