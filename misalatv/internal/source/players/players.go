// Package players is the source for the video players of the computer
// MiSalaTV runs on: VLC and the other desktop players of Linux by MPRIS,
// which they all speak; VLC on Windows and macOS by its web interface; mpv,
// anywhere, by a small script of MiSalaTV's. A player says which file plays,
// its place and its length; what film or episode it is comes from the file's
// name. A file that is neither is never reported: it may be a home video.
package players

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/release"
)

const every = 4 * time.Second

// The players' ids: "vlc" and "mpv" for the two known by name, "player." and
// its name for the rest.
var (
	VLC = model.App{ID: "vlc", Name: "VLC"}
	MPV = model.App{ID: "mpv", Name: "mpv"}
)

// IsPlayer says whether an app id is one of these players'.
func IsPlayer(id string) bool {
	return id == VLC.ID || id == MPV.ID || strings.HasPrefix(id, "player.")
}

// Play is what one player has open.
type Play struct {
	App    model.App
	File   string // its path or address
	Title  string // the title written inside the file, "" if none
	Paused bool
	Pos    time.Duration
	Length time.Duration
	Video  *model.Video // nil when the player does not say
}

// Source reads the players every few seconds.
type Source struct {
	DeviceID int64
	StateDir string // where mpv's script writes
	Web      *Web   // VLC's web interface, nil without one
	Log      *slog.Logger
	// Recognize says what a file is, as a hint; ok only for films and
	// episodes. An error is a failed lookup, worth trying again.
	Recognize func(ctx context.Context, p Play) (h model.Hint, ok bool, err error)

	known map[string]answer
	bus   *bus
}

type answer struct {
	hint  model.Hint
	ok    bool
	retry time.Time // after a failed lookup
}

func (s *Source) Kind() string { return "player" }

// Run implements source.Source.
func (s *Source) Run(ctx context.Context, emit func(model.Observation)) error {
	t := time.NewTicker(every)
	defer t.Stop()
	defer s.closeBus()
	for {
		emit(s.observe(ctx, s.plays(ctx)))
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// plays is every player's open file.
func (s *Source) plays(ctx context.Context) []Play {
	mpv := readMPV(s.StateDir, time.Now())
	var out []Play
	for _, p := range s.mpris(ctx) {
		if p.App.ID == MPV.ID && len(mpv) > 0 {
			continue // mpv's own script says more than its MPRIS plugin
		}
		out = append(out, p)
	}
	out = append(out, mpv...)
	if s.Web != nil {
		if p, err := s.Web.Now(ctx); err == nil && p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// observe reports the film or episode that plays: before one paused, and
// never a file that is neither.
func (s *Source) observe(ctx context.Context, ps []Play) model.Observation {
	o := model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateIdle}
	var best *Play
	var hint model.Hint
	for i, p := range ps {
		if best != nil && (p.Paused || !best.Paused) {
			continue
		}
		if h, ok := s.recognize(ctx, p); ok {
			best, hint = &ps[i], h
		}
	}
	if best == nil {
		return o
	}
	o.App, o.State, o.MediaID, o.Hint, o.Video = best.App, model.StatePlaying, best.File, hint, best.Video
	if best.Paused {
		o.State = model.StatePaused
	}
	pos, length := best.Pos, best.Length
	o.Position, o.Duration = &pos, &length
	return o
}

func (s *Source) recognize(ctx context.Context, p Play) (model.Hint, bool) {
	if p.Length <= 0 || s.Recognize == nil || !(release.IsVideo(p.File) || p.Video != nil) {
		return model.Hint{}, false // still opening, a live channel, or music
	}
	key := p.File + "\x00" + p.Title
	if a, ok := s.known[key]; ok && (a.retry.IsZero() || time.Now().Before(a.retry)) {
		return a.hint, a.ok
	}
	h, ok, err := s.Recognize(ctx, p)
	a := answer{hint: h, ok: ok}
	if err != nil {
		if s.Log != nil && ctx.Err() == nil {
			s.Log.Warn("could not look up what the player plays", "err", err)
		}
		a.retry = time.Now().Add(30 * time.Second)
	}
	if s.known == nil || len(s.known) > 200 {
		s.known = map[string]answer{}
	}
	s.known[key] = a
	return a.hint, a.ok
}

// closeBus ends the connection to the desktop.
func (s *Source) closeBus() {
	if s.bus != nil {
		s.bus.close()
		s.bus = nil
	}
}
