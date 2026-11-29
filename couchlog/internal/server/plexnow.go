package server

import (
	"context"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/api"
	"github.com/ALi3naTEd0/couchlog/internal/model"
	"github.com/ALi3naTEd0/couchlog/internal/source/plex"
)

// plexNow is what Plex plays right now, asked once for the dashboard and
// the Discord status alike.
type plexNow struct {
	mu      sync.Mutex
	at      time.Time // last answer
	okAt    time.Time // last answer without an error
	now     []plex.Now
	lastErr string
}

const (
	plexNowFresh = 3 * time.Second  // answers this young are reused
	plexNowKeep  = 30 * time.Second // on an error, the last good answer still stands this long
)

// plexPlaying is what Plex plays on your account, playing first. A failed
// request is logged (once per different error) and, for a short while,
// answered with the last good result, so a hiccup does not blank the
// dashboard and the Discord status.
func (s *Server) plexPlaying(ctx context.Context) []plex.Now {
	s.mu.Lock()
	px := s.plex
	s.mu.Unlock()
	if px == nil {
		return nil
	}
	p := &s.plexNow
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Since(p.at) < plexNowFresh {
		return p.now
	}
	now, err := px.NowPlaying(ctx)
	p.at = time.Now()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg != p.lastErr {
		if msg != "" {
			s.Log.Warn("Plex now playing", "err", err)
		} else {
			s.Log.Info("Plex now playing answers again")
		}
		p.lastErr = msg
	}
	if err != nil {
		if time.Since(p.okAt) > plexNowKeep {
			p.now = nil
		}
		return p.now
	}
	p.now, p.okAt = now, p.at
	return now
}

// PlexSessions are what Plex plays, as the dashboard's live sessions: it is
// not recorded as a session from the box (Plex imports it with exact IDs
// when it ends), so without this the dashboard said "Nothing playing".
func (s *Server) PlexSessions(ctx context.Context) []api.Session {
	s.mu.Lock()
	px := s.plex
	s.mu.Unlock()
	var out []api.Session
	for _, n := range s.plexPlaying(ctx) {
		it := n.Identity
		poster := ""
		if s.Ident != nil && (it.TMDB != 0 || it.IMDb != "") {
			poster = s.Ident.Poster(ctx, model.Item{Identity: it})
		}
		off := n.Offset
		v := api.Session{
			Device:     api.Device{ID: px.DeviceID, Kind: "plex", Name: n.Device},
			App:        api.App{ID: "plex", Name: "Plex"},
			StartedAt:  time.Now().Add(-off).Truncate(time.Second),
			LastSeenAt: time.Now().Truncate(time.Second),
			Open:       true,
			Live:       "plex",
			Paused:     n.State == model.StatePaused,
			LiveSec:    secs(&off),
			Quality:    api.QualityOf(n.Video),
			Items: []api.Item{{Kind: string(it.Kind), Title: it.Title, Year: it.Year, Season: it.Season, Episode: it.Episode,
				EpisodeTitle: it.EpisodeTitle, Poster: poster, RuntimeMin: int(n.Duration.Minutes()),
				IDs: api.IDs{TMDB: it.TMDB, TVDB: it.TVDB, IMDb: it.IMDb}, Links: api.LinksOf(it), Deliveries: map[string]api.Delivery{}}},
		}
		if n.Duration > 0 {
			p := min(1, max(0, float64(off)/float64(n.Duration)))
			v.Progress = &p
			if !v.Paused && off < n.Duration {
				end := time.Now().Add(n.Duration - off).Truncate(time.Second)
				v.EndsAt = &end
			}
		}
		out = append(out, v)
	}
	return out
}

func secs(d *time.Duration) *int {
	if d == nil {
		return nil
	}
	n := int(d.Seconds())
	return &n
}
