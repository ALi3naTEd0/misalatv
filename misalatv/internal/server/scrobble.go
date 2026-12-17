package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// scrobbler follows what plays and tells the live destinations (Trakt,
// Simkl) as it happens: start when it plays or resumes or after a seek,
// pause when it pauses, stop when it ends. Only identified titles with a
// real runtime and a real position (the Android TV box, Plex) are followed;
// everything else still goes when it ends, by the usual send.
type scrobbler struct {
	sinks     []sink.Live
	threshold float64 // percent that counts as watched (80–100)
	log       *slog.Logger
	quiet     quiet
	// watched is told when a destination counted a recorded item as
	// watched, so its delivery shows as sent.
	watched func(ctx context.Context, itemID int64, sink string)
	// found is told whether a destination has the title, as its answer to
	// a start says, and its page there when that is known.
	found func(ctx context.Context, sink string, it model.Item, has bool, page string)

	mu        sync.Mutex
	plays     map[string]*livePlay // by device
	following map[int64]bool       // recorded sessions not stopped yet
}

// livePlay is one title playing on one device, as last told.
type livePlay struct {
	key      string // session + item: a new one is new content
	session  int64  // 0 for Plex (not recorded until Plex says it was watched)
	item     model.Item
	state    model.PlayState
	progress float64 // percent
	at       time.Time
	started  bool // a start was sent: a stop is owed
	// retry: destinations whose start failed (a network hiccup, or they
	// asked to wait), and from when it may be sent to them again while this
	// keeps playing.
	retry map[string]time.Time
}

// play is what one device is doing now.
type play struct {
	device   string
	session  int64
	item     model.Item
	state    model.PlayState
	progress float64
}

func (p play) key() string {
	return fmt.Sprintf("%d:%d:%d:%s", p.session, p.item.ID, p.item.TMDB, p.item.IMDb)
}

// Following says whether a recorded session is still followed live (its
// stop not sent yet): the usual send waits for it.
func (sc *scrobbler) Following(sessionID int64, sinkName string) bool {
	if sc == nil || !slices.ContainsFunc(sc.sinks, func(s sink.Live) bool { return s.Name() == sinkName }) {
		return false
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.following[sessionID]
}

// progressOf is position over runtime, in percent; ok is false when either
// is unknown or the runtime is only an estimate.
func progressOf(it model.Item, pos *time.Duration) (float64, bool) {
	if pos == nil || it.RuntimeMinutes <= 0 || it.RuntimeEstimated || it.Guessed {
		return 0, false
	}
	return math.Min(100, math.Max(0, 100*pos.Minutes()/float64(it.RuntimeMinutes))), true
}

// update compares what plays now with what was told and sends the
// difference. now lists every device that plays or is paused.
func (sc *scrobbler) update(ctx context.Context, now []play, at time.Time) {
	sc.mu.Lock()
	if sc.plays == nil {
		sc.plays, sc.following = map[string]*livePlay{}, map[int64]bool{}
	}
	type call struct {
		action string
		p      livePlay
		device string
		only   map[string]bool // nil = every destination
	}
	var calls []call
	var unfollow []int64 // after their stop is sent
	seen := map[string]bool{}
	for _, p := range now {
		seen[p.device] = true
		prev := sc.plays[p.device]
		if prev != nil && prev.key != p.key() { // new content on that device
			if prev.started {
				calls = append(calls, call{action: "stop", p: *prev, device: p.device})
			}
			unfollow = append(unfollow, prev.session)
			prev = nil
		}
		if prev == nil {
			prev = &livePlay{key: p.key(), session: p.session, item: p.item, state: p.state, progress: p.progress, at: at}
			sc.plays[p.device] = prev
			if p.session != 0 {
				sc.following[p.session] = true
			}
			if p.state == model.StatePlaying {
				prev.started = true
				calls = append(calls, call{action: "start", p: *prev, device: p.device})
			}
			continue
		}
		expected := prev.progress
		if prev.state == model.StatePlaying && p.item.RuntimeMinutes > 0 {
			expected += 100 * at.Sub(prev.at).Minutes() / float64(p.item.RuntimeMinutes)
		}
		seek := math.Abs(p.progress-expected) > 2
		was := prev.state
		prev.state, prev.progress, prev.at, prev.item = p.state, p.progress, at, p.item
		switch {
		case p.state == model.StatePlaying && (was != model.StatePlaying || seek):
			prev.started = true
			calls = append(calls, call{action: "start", p: *prev, device: p.device})
		case p.state == model.StatePaused && was == model.StatePlaying && p.progress < 80:
			// past 80 % the services only take a stop: the pause waits
			calls = append(calls, call{action: "pause", p: *prev, device: p.device})
		case p.state == model.StatePlaying && len(prev.retry) > 0:
			only := map[string]bool{}
			for name, from := range prev.retry {
				if !at.Before(from) {
					only[name] = true
				}
			}
			if len(only) > 0 {
				calls = append(calls, call{action: "start", p: *prev, device: p.device, only: only})
			}
		}
	}
	for dev, prev := range sc.plays { // stopped, or the device went idle
		if seen[dev] {
			continue
		}
		if prev.started {
			calls = append(calls, call{action: "stop", p: *prev, device: dev})
		}
		unfollow = append(unfollow, prev.session)
		delete(sc.plays, dev)
	}
	sc.mu.Unlock()
	defer func() {
		sc.mu.Lock()
		for _, id := range unfollow {
			if !slices.ContainsFunc(now, func(p play) bool { return p.session == id }) {
				delete(sc.following, id)
			}
		}
		sc.mu.Unlock()
	}()

	for _, c := range calls {
		progress := c.p.progress
		if c.action == "stop" && progress < sc.threshold {
			// less than you count as watched: keep it "in progress" there,
			// whatever the service's own 80 % says
			progress = math.Min(progress, 79)
		}
		for _, sk := range sc.sinks {
			if c.only != nil && !c.only[sk.Name()] {
				continue
			}
			watched, err := sk.Scrobble(ctx, c.action, c.p.item, progress)
			if c.action == "start" {
				sc.noteStart(c.device, c.p.key, sk.Name(), err)
				var st *sink.Status
				var rl *sink.RateLimited
				switch none := errors.As(err, &st) && st.Code == http.StatusNotFound; {
				case sc.found == nil:
				case err == nil || none:
					sc.found(ctx, sk.Name(), c.p.item, !none, "")
				case errors.As(err, &rl): // it has to wait; its page may be found all the same
					if f, ok := sk.(sink.Finder); ok {
						if page, err := f.Find(ctx, c.p.item); err == nil {
							sc.found(ctx, sk.Name(), c.p.item, page != "", page)
						}
					}
				}
			}
			switch {
			case err != nil && sc.quiet.seen(sk.Name(), err):
			case err != nil:
				sc.log.Warn("scrobble", "to", sk.Name(), "action", c.action, "title", c.p.item.Title, "err", err)
			case watched:
				if sc.watched != nil && c.p.session != 0 && c.p.item.ID != 0 {
					sc.watched(ctx, c.p.item.ID, sk.Name())
				}
				sc.log.Info("watched (live)", "to", sk.Name(), "title", c.p.item.Title, "season", c.p.item.Season,
					"episode", c.p.item.Episode, "progress", math.Round(progress))
			case c.action == "start":
				sc.log.Info("watching now", "to", sk.Name(), "title", c.p.item.Title, "season", c.p.item.Season,
					"episode", c.p.item.Episode, "progress", math.Round(progress))
			default:
				sc.log.Debug("scrobble", "to", sk.Name(), "action", c.action, "title", c.p.item.Title, "progress", math.Round(progress))
			}
		}
	}
}

// again says whether a failed start may work if sent again, and from when:
// after a network hiccup or the service's own trouble at once, after being
// asked to wait when that wait is over, and never after an answer like
// "this is not on Trakt" (404).
func again(err error) (from time.Time, ok bool) {
	var rl *sink.RateLimited
	if errors.As(err, &rl) {
		return rl.Until, true
	}
	var st *sink.Status
	if errors.As(err, &st) {
		return time.Time{}, st.Code == http.StatusRequestTimeout || st.Code == http.StatusTooManyRequests || st.Code >= 500
	}
	return time.Time{}, err != nil
}

// noteStart remembers a destination whose start failed, to send it again,
// and forgets it once one goes through or cannot.
func (sc *scrobbler) noteStart(device, key, sinkName string, err error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	lp := sc.plays[device]
	if lp == nil || lp.key != key {
		return
	}
	from, ok := again(err)
	if !ok {
		delete(lp.retry, sinkName)
		return
	}
	if lp.retry == nil {
		lp.retry = map[string]time.Time{}
	}
	lp.retry[sinkName] = from
}

// forget drops the plays of sessions you hid without telling the
// destinations a stop: a stop past 80 % would mark it watched there. What
// a stop already marked is taken back out by the send (see SetHidden).
func (sc *scrobbler) forget(sessions []int64) {
	if len(sessions) == 0 {
		return
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for dev, p := range sc.plays {
		if p.session != 0 && slices.Contains(sessions, p.session) {
			delete(sc.plays, dev)
		}
	}
	for _, id := range sessions {
		delete(sc.following, id)
	}
}

// scrobbleLoop tells the live destinations what plays, every 5 seconds.
func (s *Server) scrobbleLoop(ctx context.Context, sc *scrobbler) {
	for {
		plays, hidden := s.livePlays(ctx)
		sc.forget(hidden)
		sc.update(ctx, plays, time.Now())
		select {
		case <-ctx.Done():
			return // no stop: after a restart the same play is picked up again
		case <-time.After(5 * time.Second):
		}
	}
}

// shortestFilm: a shorter video on a film's page is its trailer or a clip.
const shortestFilm = 40 * time.Minute

// videoRuntime is the length, in minutes, of a film no one lists a length
// for (The Boy on the Milk Carton), from the page's own player: 0 when it
// is known already or the video cannot be the whole film. Without it the
// film is neither followed live nor sent.
func videoRuntime(it model.Item, o model.Observation) int {
	if it.Kind != model.KindMovie || it.Guessed || (it.RuntimeMinutes > 0 && !it.RuntimeEstimated) ||
		o.Ad || o.Position == nil || o.Duration == nil || *o.Duration < shortestFilm {
		return 0
	}
	return int(o.Duration.Minutes())
}

// appEpisodeRuntime is the length, in minutes, of an episode whose length
// is unknown or only an estimate (TheTVDB's and Trakt's usual slot for an
// "Episode 3" TMDB has not filled in), from the app playing it: 0 when the
// length is known already or the app's is no episode's (an ad, a clip).
func appEpisodeRuntime(it model.Item, o model.Observation) int {
	if it.Kind != model.KindEpisode || it.Guessed || (it.RuntimeMinutes > 0 && !it.RuntimeEstimated) ||
		o.Ad || o.Position == nil || o.Duration == nil || *o.Duration < shortestEpisode || *o.Duration > longestEpisode {
		return 0
	}
	return int(o.Duration.Round(time.Minute).Minutes())
}

// shortestEpisode and longestEpisode bound what an app's length can be for
// a whole episode: shorter is a preview, longer a stream with no end.
const (
	shortestEpisode = 10 * time.Minute
	longestEpisode  = 4 * time.Hour
)

// livePlays is what the box and Plex play or have paused, identified, with
// a real position and runtime. Plex on the box is the linked server's to
// tell while it sees a play (as for the Discord status), so a title is
// never told twice.
func (s *Server) livePlays(ctx context.Context) (out []play, hidden []int64) {
	type boxPlex struct {
		session int64
		item    model.Item
	}
	var onBox []boxPlex // Plex on the box, told by the server: the same viewing
	for _, d := range filterKind(s.deviceTrackers(), playerKinds...) {
		o, sess := d.tr.Last()
		if sess == nil || notShownOnTV[o.App.ID] || o.PositionUnsure || (o.State != model.StatePlaying && o.State != model.StatePaused) {
			continue
		}
		if isPlexApp(o.App.ID) && s.plexServerSees(ctx) {
			if its, err := s.Store.Items(ctx, sess.ID); err == nil && len(its) > 0 {
				onBox = append(onBox, boxPlex{sess.ID, its[len(its)-1]})
			}
			continue // the linked server tells it below: never twice
		}
		// hidden since (not yours): no longer told, and no stop
		if cur, err := s.Store.Session(ctx, sess.ID); err == nil && cur.Hidden == model.Ignored {
			hidden = append(hidden, sess.ID)
			continue
		}
		its, err := s.Store.Items(ctx, sess.ID)
		if err != nil || len(its) == 0 {
			continue
		}
		it := its[len(its)-1]
		if m := videoRuntime(it, o); m > 0 && d.kind == "browser" {
			if err := s.Store.SetRuntime(ctx, it.ID, m); err != nil {
				s.Log.Warn("film length from the browser", "err", err)
			} else {
				it.RuntimeMinutes, it.RuntimeEstimated = m, false
				s.Log.Info("film length from the browser", "item", it.ID, "tmdb", it.TMDB, "minutes", m)
			}
		}
		if m := appEpisodeRuntime(it, o); m > 0 && d.kind == "androidtv" {
			if err := s.Store.SetRuntime(ctx, it.ID, m); err != nil {
				s.Log.Warn("episode length from the app", "err", err)
			} else {
				s.Log.Info("episode length from the app", "item", it.ID, "tmdb", it.TMDB, "season", it.Season, "episode", it.Episode, "was", it.RuntimeMinutes, "minutes", m)
				it.RuntimeMinutes, it.RuntimeEstimated = m, false
			}
		}
		if p, ok := progressOf(it, o.Position); ok {
			out = append(out, play{device: "tv:" + d.name, session: sess.ID, item: it, state: o.State, progress: p})
		}
	}
	for _, p := range s.plexPlaying(ctx) {
		if p.Identity.TMDB == 0 && p.Identity.IMDb == "" && p.Identity.TVDB == 0 {
			continue
		}
		it := model.Item{Identity: p.Identity, RuntimeMinutes: int(p.Duration.Minutes())}
		var session int64
		// the box recorded this same viewing: it is that session's item,
		// whose delivery the live stop settles, and Plex knows its length
		for _, b := range onBox {
			if b.item.Guessed || !b.item.SameTitle(p.Identity) {
				continue
			}
			session, it.ID = b.session, b.item.ID
			if (b.item.RuntimeMinutes == 0 || b.item.RuntimeEstimated) && it.RuntimeMinutes > 0 {
				if err := s.Store.SetRuntime(ctx, b.item.ID, it.RuntimeMinutes); err != nil {
					s.Log.Warn("runtime from plex", "err", err)
				}
			}
			break
		}
		off := p.Offset
		if pr, ok := progressOf(it, &off); ok {
			out = append(out, play{device: "plex:" + p.Device, session: session, item: it, state: p.State, progress: pr})
		}
	}
	return out, hidden
}
