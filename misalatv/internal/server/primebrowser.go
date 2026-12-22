package server

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// Amazon ends the session MiSalaTV holds after a while without reads, and
// opens the same history in your own browser without asking anything. So a
// browser with the extension, where you turned it on, reads it: it asks here
// whether a Prime Video viewing waits for its title, and only then opens the
// watch history in a background tab, sends what it lists and closes it.
// Nothing of the browser's session (cookies) ever comes here.

// browserPrimePath is where the extension asks (GET) and answers (POST).
const browserPrimePath = "/api/v1/browser/prime"

// primeBrowserWaits is how long after each read the next one waits while the
// same viewing has no title: Prime lists it at the start or some minutes in.
// After the last one it is left alone until another viewing starts.
var primeBrowserWaits = []time.Duration{3 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

const (
	// primeBrowserOn: a browser that asked this recently reads Prime.
	primeBrowserOn = 24 * time.Hour
	// primeBrowserFail is the wait after the history did not open.
	primeBrowserFail = time.Hour
)

type primeBrowser struct {
	mu      sync.Mutex
	name    string    // the browser that reads, by its device
	seen    time.Time // it last asked
	newest  int64     // the newest viewing without a title
	reads   int       // reads made for it
	next    time.Time // no read before this
	read    time.Time // the history last arrived
	profile string    // the profile it was of
	err     string    // why the last read did not arrive
}

// due says whether to read now, and counts it.
func (b *primeBrowser) due(newest int64, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if newest != b.newest {
		b.newest, b.reads = newest, 0
		if b.err == "" && now.Sub(b.read) > prime.MinGap {
			b.next = time.Time{}
		}
	}
	if now.Before(b.next) || b.reads > len(primeBrowserWaits) {
		return false
	}
	b.next = now.Add(primeBrowserWaits[min(b.reads, len(primeBrowserWaits)-1)])
	b.reads++
	return true
}

// again forgets the waits: you asked to look it up now.
func (b *primeBrowser) again(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reads, b.next = 0, time.Time{}
	if now.Sub(b.read) < prime.MinGap {
		b.next = b.read.Add(prime.MinGap)
	}
}

// status is the browser that reads Prime ("" when none does), the profile
// it reads and what went wrong the last time.
func (b *primeBrowser) status(now time.Time) (name, profile, err string, read time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.name == "" || now.Sub(b.seen) > primeBrowserOn {
		return "", "", "", time.Time{}
	}
	return b.name, b.profile, b.err, b.read
}

// primeByBrowser says whether the browser is to read the history now: some
// viewing of the week waits for its title and MiSalaTV's own session does
// not read it.
func (s *Server) primeByBrowser(ctx context.Context, now time.Time) bool {
	if c := s.primeClient(); c != nil && (s.primeAllowed() || s.primeRefused()) {
		return false // it reads by itself, or Amazon asked to wait
	}
	pending, err := s.Store.Unidentified(ctx, prime.Apps, now.AddDate(0, 0, -7))
	if err != nil {
		return false
	}
	var newest int64
	for _, p := range pending {
		if p.LastPlayAt.Sub(p.StartedAt) >= time.Minute {
			newest = max(newest, p.ID)
		}
	}
	return newest != 0 && s.pvBrowser.due(newest, now)
}

// primeHistory is what the extension sends: the history's entries, or why
// there are none.
type primeHistory struct {
	Error   string `json:"error,omitempty"` // "closed": it did not open (Amazon asks to sign in); "empty": no history in it
	Profile string `json:"profile"`
	Entries []struct {
		ID           string `json:"id"`
		Title        string `json:"title"`
		Kind         string `json:"kind"`
		EpisodeID    string `json:"episode_id"`
		EpisodeTitle string `json:"episode_title"`
		Time         int64  `json:"time"` // ms
	} `json:"entries"`
}

func (h primeHistory) viewed() []prime.Viewed {
	var out []prime.Viewed
	for _, e := range h.Entries {
		if e.Time <= 0 {
			continue
		}
		out = append(out, prime.Viewed{Profile: h.Profile, ID: e.ID, Title: html.UnescapeString(e.Title), Kind: e.Kind,
			EpisodeID: e.EpisodeID, EpisodeTitle: html.UnescapeString(e.EpisodeTitle), Time: time.UnixMilli(e.Time)})
	}
	return out
}

// takePrimeHistory matches what a browser read with the viewings that wait.
func (s *Server) takePrimeHistory(ctx context.Context, h primeHistory, now time.Time) (int, error) {
	b := &s.pvBrowser
	b.mu.Lock()
	switch h.Error {
	case "":
		b.read, b.profile, b.err = now, h.Profile, ""
	case "empty":
		b.err, b.next = "Prime Video's watch history opened in your browser without a list", now.Add(primeBrowserFail)
	default:
		b.err, b.next = "Prime Video's watch history did not open in your browser: open primevideo.com there and sign in", now.Add(primeBrowserFail)
	}
	why := b.err
	b.mu.Unlock()
	if why != "" {
		s.Log.Info("Prime Video not read by the browser", "why", why)
		return 0, nil
	}
	pending, err := s.Store.Unidentified(ctx, prime.Apps, now.AddDate(0, 0, -7))
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	viewed := h.viewed()
	s.Log.Info("Prime Video history read", "by", "browser", "entries", len(viewed), "waiting", len(pending))
	return s.matchPrime(ctx, pending, viewed)
}

func (s *Server) primeBrowserRoutes(mux *http.ServeMux) {
	linked := func(w http.ResponseWriter, r *http.Request) string {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		id, name := s.browserDevice(r.Context(), strings.TrimSpace(tok))
		if id == 0 {
			http.Error(w, "this browser is not linked: open the extension and link it again", http.StatusUnauthorized)
			return ""
		}
		return name
	}
	mux.HandleFunc("GET "+browserPrimePath, func(w http.ResponseWriter, r *http.Request) {
		name := linked(w, r)
		if name == "" {
			return
		}
		b := &s.pvBrowser
		b.mu.Lock()
		b.name, b.seen = name, time.Now()
		b.mu.Unlock()
		writeJSONResp(w, map[string]bool{"read": s.primeByBrowser(r.Context(), time.Now())})
	})
	mux.HandleFunc("POST "+browserPrimePath, func(w http.ResponseWriter, r *http.Request) {
		if linked(w, r) == "" {
			return
		}
		var h primeHistory
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&h); err != nil {
			http.Error(w, "bad history", http.StatusBadRequest)
			return
		}
		// identifying asks TMDB: it goes on if the browser hangs up
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		defer cancel()
		n, err := s.takePrimeHistory(ctx, h, time.Now())
		if err != nil && !errors.Is(err, context.Canceled) {
			s.Log.Warn("Prime Video", "err", err)
		}
		if n > 0 {
			s.Log.Info("Prime Video sessions identified", "count", n, "by", "browser")
		}
		writeJSONResp(w, map[string]int{"identified": n})
	})
}
