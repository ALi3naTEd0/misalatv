package server

import (
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
)

// plexNow is what Plex plays right now, asked once for the dashboard and
// the Discord status alike.
type plexNow struct {
	mu      sync.Mutex
	at      time.Time // last answer
	okAt    time.Time // last answer without an error
	now     []plex.Now
	lastErr string
	boxes   map[string]string // a player away from home's address -> the box it turned out to be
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
	for _, n := range s.plexShowing(ctx) {
		it := n.Identity
		poster := ""
		if s.Ident != nil && (it.TMDB != 0 || it.IMDb != "") {
			poster = s.Ident.Poster(ctx, model.Item{Identity: it})
		}
		off, seen := n.Offset, time.Now()
		if pos, at, ok := s.boxPosition(ctx, it); ok {
			off, seen = pos, at
		}
		matches, err := s.Store.Matches(ctx, it)
		if err != nil {
			s.Log.Warn("plex: links", "err", err)
		}
		v := api.Session{
			Device:     api.Device{ID: px.DeviceID, Kind: "plex", Name: n.Device},
			App:        api.App{ID: "plex", Name: "Plex"},
			StartedAt:  time.Now().Add(-off).Truncate(time.Second),
			LastSeenAt: seen,
			Open:       true,
			Live:       "plex",
			Paused:     n.State == model.StatePaused,
			LiveSec:    secs(&off),
			Quality:    api.QualityOf(n.Video),
			Items: []api.Item{{Kind: string(it.Kind), Title: it.Title, Year: it.Year, Season: it.Season, Episode: it.Episode,
				EpisodeTitle: it.EpisodeTitle, Poster: poster, RuntimeMin: int(n.Duration.Minutes()),
				IDs: api.IDs{TMDB: it.TMDB, TVDB: it.TVDB, IMDb: it.IMDb}, Links: api.LinksOf(it, matches), Deliveries: map[string]api.Delivery{}}},
		}
		if n.Duration > 0 {
			d := n.Duration
			v.DurationSecs = secs(&d) // to the second: TMDB-style whole minutes put the bar off
			p := min(1, max(0, float64(off)/float64(n.Duration)))
			v.Progress = &p
			if !v.Paused && off < n.Duration {
				end := seen.Add(n.Duration - off).Truncate(time.Second)
				v.EndsAt = &end
			}
		}
		out = append(out, v)
	}
	return out
}

// plexEnded tells a Plex session paused at the very end: the Plex app keeps
// it open after the credits roll (still "paused" at 100%) until it is
// closed, even while the box already plays something else. By then Plex
// has marked it watched and it was imported, so it is not playing anymore.
func plexEnded(n plex.Now) bool {
	return n.State == model.StatePaused && n.Duration > 0 && n.Offset >= n.Duration-time.Minute
}

// plexShowing is what Plex plays for the dashboard and Discord: without the
// sessions left paused at the end. A player on a box MiSalaTV reads goes by
// the box's name, so the same box is not "Xiaomi Box" for Plex and "Android
// TV" for everything else.
func (s *Server) plexShowing(ctx context.Context) []plex.Now {
	var out []plex.Now
	for _, n := range s.plexPlaying(ctx) {
		if !plexEnded(n) {
			n.Identity = s.catalogNamed(ctx, n.Identity)
			if name := s.boxOf(ctx, n); name != "" {
				n.Device = name
			}
			out = append(out, n)
		}
	}
	return out
}

// boxOf is the name of the box a Plex player is on, or "". By its address;
// with a VPN on the box Plex sees the VPN's, so then by what plays: the box's
// Plex app in the same title is that player. It is remembered, as the box
// says nothing of the title while it loads or after a long pause. A player at
// another address of the home network is another device.
func (s *Server) boxOf(ctx context.Context, n plex.Now) string {
	if name := s.boxNamed(n.Address); name != "" {
		return name
	}
	ip, err := netip.ParseAddr(n.Address)
	if err != nil || ip.IsPrivate() || ip.IsLoopback() {
		return ""
	}
	p := &s.plexNow
	key := n.Device + "|" + n.Address
	d, _, playing := s.boxPlaying(ctx, n.Identity)
	p.mu.Lock()
	defer p.mu.Unlock()
	if playing {
		if p.boxes == nil {
			p.boxes = map[string]string{}
		}
		p.boxes[key] = d.name
	}
	return p.boxes[key]
}

// boxNamed is the name of the box at this address, or "".
func (s *Server) boxNamed(addr string) string {
	if addr == "" {
		return ""
	}
	for _, d := range filterKind(s.deviceTrackers(), "androidtv") {
		if hostOnly(d.host) == addr {
			return d.name
		}
	}
	return ""
}

// catalogNamed gives a title from Plex the name and year TMDB lists for its
// ID, the ones the box's session and Trakt and Simkl use: Plex may date a
// film by its festival premiere (Your Fat Friend: Plex 2023, TMDB 2024),
// and the Discord status flipped between the two.
func (s *Server) catalogNamed(ctx context.Context, id model.Identity) model.Identity {
	if s.Ident == nil || id.TMDB == 0 {
		return id
	}
	k := identify.Movie
	if id.Kind == model.KindEpisode {
		k = identify.Show
	}
	t, err := s.Ident.Catalog.Get(ctx, k, id.TMDB)
	if err != nil || t.Title == "" {
		return id
	}
	id.Title = t.Title
	if t.Year != 0 {
		id.Year = t.Year
	}
	return id
}

func secs(d *time.Duration) *int {
	if d == nil {
		return nil
	}
	n := int(d.Seconds())
	return &n
}

// boxPosition is where the box's Plex app is in the same title: the box
// reads it every few seconds, while Plex's own offset is the player's last
// report to the server (up to ten seconds old), so the bar jumped back.
func (s *Server) boxPosition(ctx context.Context, id model.Identity) (time.Duration, time.Time, bool) {
	_, o, ok := s.boxPlaying(ctx, id)
	if !ok || o.Position == nil || o.PositionUnsure {
		return 0, time.Time{}, false
	}
	return *o.Position, o.At, true
}

// boxPlaying is the box whose Plex app has this title open, and what it last
// said of it.
func (s *Server) boxPlaying(ctx context.Context, id model.Identity) (deviceTracker, model.Observation, bool) {
	for _, d := range filterKind(s.deviceTrackers(), "androidtv") {
		o, sess := d.tr.Last()
		if sess == nil || !isPlexApp(o.App.ID) || time.Since(o.At) > 30*time.Second {
			continue
		}
		its, err := s.Store.Items(ctx, sess.ID)
		if err != nil || len(its) == 0 || !its[len(its)-1].SameTitle(id) {
			continue
		}
		return d, o, true
	}
	return deviceTracker{}, model.Observation{}, false
}
