// Package engine turns what a device reports (observations) into playback
// sessions. It applies tvpresence's rules unchanged: those rules are the
// reference the parallel run compares against.
//
// The database is the source of truth, not the tracker: the dashboard may
// close or split a session (next episode) at any moment, and the tracker
// picks that up on its next observation. Time comes from the observations,
// never from the wall clock, so every rule is testable with made-up times.
package engine

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Config holds the session rules. Zero fields take the defaults.
type Config struct {
	MinPlayed      time.Duration            // shorter unidentified sessions are dropped (120 s)
	MinPlayedByApp map[string]time.Duration // per-app minimum; under it kept hidden as Short (YouTube 20 min)
	PauseTimeout   time.Duration            // paused or in menus this long ends the session (30 min)
	CloseGrace     time.Duration            // no recorded app in front this long closes it (60 s)
	StopTimeout    time.Duration            // the app in front with no player (stopped, back in its menus) this long ends it (3 min)
	ResumeWindow   time.Duration            // after a restart, keep the open session if seen this recently (10 min)
	ReopenWithin   time.Duration            // same title back within this continues the session, where media ids are titles (6 h)
	MaxGap         time.Duration            // a longer gap between observations is not counted as playback (30 s)
	ExcludeApps    map[string]bool          // never recorded (music, Twitch)
}

// Defaults are tvpresence's values.
var Defaults = Config{
	MinPlayed: 120 * time.Second,
	MinPlayedByApp: map[string]time.Duration{
		"com.google.android.youtube.tv": 20 * time.Minute,
		"com.amazon.firetv.youtube":     20 * time.Minute,
		"youtube.leanback.v4":           20 * time.Minute,
		"web.youtube":                   20 * time.Minute,
	},
	PauseTimeout: 30 * time.Minute,
	CloseGrace:   60 * time.Second,
	StopTimeout:  3 * time.Minute,
	ResumeWindow: 10 * time.Minute,
	ReopenWithin: 6 * time.Hour,
	MaxGap:       30 * time.Second,
	// Music and Twitch are not viewings. Plex is read on the box like any
	// app; a linked Plex server adds its exact IDs (see server.plexOnBox).
	ExcludeApps: map[string]bool{
		"com.spotify.tv.android":             true,
		"tv.twitch.android.app":              true,
		"com.google.android.youtube.tvmusic": true,
	},
}

func (c Config) withDefaults() Config {
	d := Defaults
	if c.MinPlayed > 0 {
		d.MinPlayed = c.MinPlayed
	}
	if c.MinPlayedByApp != nil {
		d.MinPlayedByApp = c.MinPlayedByApp
	}
	if c.PauseTimeout > 0 {
		d.PauseTimeout = c.PauseTimeout
	}
	if c.CloseGrace > 0 {
		d.CloseGrace = c.CloseGrace
	}
	if c.StopTimeout > 0 {
		d.StopTimeout = c.StopTimeout
	}
	if c.ResumeWindow > 0 {
		d.ResumeWindow = c.ResumeWindow
	}
	if c.ReopenWithin > 0 {
		d.ReopenWithin = c.ReopenWithin
	}
	if c.MaxGap > 0 {
		d.MaxGap = c.MaxGap
	}
	if c.ExcludeApps != nil {
		d.ExcludeApps = c.ExcludeApps
	}
	return d
}

// Device says how far the tracker can trust what a device reports.
type Device struct {
	ID int64
	// TitleMediaIDs: the media id is the published title (Android TV), so a
	// new one is new content even without passing through a menu, and coming
	// back to it within ReopenWithin continues the old session. Where the
	// media id also changes on credits and ads, it only splits after the
	// app's menu.
	TitleMediaIDs bool
}

// Event is what the tracker did with an observation, for logs and the
// dashboard's live view.
type Event struct {
	Kind    EventKind
	Session int64
	Reason  string // why it closed
	Outcome store.CloseOutcome
}

// EventKind names a session change.
type EventKind string

const (
	Opened   EventKind = "opened"
	Resumed  EventKind = "resumed" // same title came back, or kept after a restart
	AutoNext EventKind = "next"    // the app autoplayed the next episode: split onto it
	Ended    EventKind = "closed"
)

// Tracker follows one device. It is not safe for concurrent use: feed it
// from the one goroutine that reads the device's source.
type Tracker struct {
	st  *store.Store
	dev Device
	cfg Config
	log *slog.Logger

	lastAt      time.Time // previous observation
	prevPlaying bool      // the previous observation was playing
	idleSince   time.Time // since when no recorded app is in front; zero if one is
	leftPlayer  bool      // the app is in front but its player is not (menu)
	playerDown  bool      // the app in front reported no player since it last played
	blank       time.Time // since when nothing is in front, its app not said to be in its menus either
	hdr         string    // dynamic range playing now
	hdrFor      int64     // the session it was seen in
	sdr         bool      // the picture was read, with no range: SDR

	// The last session closed as finished, and where it was paused: playing on
	// from there is the same one (an app without titles says nothing else).
	finished   int64
	finishedAt time.Duration

	// The session left when its player went and came back at another place,
	// where it was, and the one opened then: a title takes a moment to say
	// its real place, and at that same one it was the same title after all.
	left   int64
	leftAt time.Duration
	leftTo int64

	// OnEvent, if set, is called for every session change.
	OnEvent func(Event)

	startPos map[int64]time.Duration // session -> first real position seen in it
	playPos  map[int64]time.Duration // session -> last real position read while playing

	lastMu   sync.Mutex
	lastObs  model.Observation
	lastSess *model.Session

	// Next, if set, returns the episode after an identified one
	// (identify.Identifier.Next). With it the tracker splits the session
	// when an app autoplays the next episode; Sinks get its deliveries.
	Next func(ctx context.Context, cur model.Item) (model.Item, error)
	// Fit checks a guessed episode against where it ended: another episode
	// when only that one's length fits (identify.Identifier.Fit). Nil: none.
	Fit   func(ctx context.Context, cur model.Item, ended time.Duration) (model.Item, bool)
	Sinks []string
}

// NewTracker starts following a device: open sessions left by a previous run
// are closed, except the latest when it was seen within ResumeWindow.
func NewTracker(ctx context.Context, st *store.Store, dev Device, cfg Config, now time.Time, log *slog.Logger) (*Tracker, error) {
	if log == nil {
		log = slog.Default()
	}
	t := &Tracker{st: st, dev: dev, cfg: cfg.withDefaults(), log: log.With("device", dev.ID)}
	closed, kept, err := st.Recover(ctx, dev.ID, t.cfg.ResumeWindow, now, t.cfg.MinPlayed, t.appMin)
	if err != nil {
		return nil, err
	}
	if closed > 0 {
		t.log.Info("closed sessions left open", "count", closed)
	}
	if kept != nil {
		t.log.Info("session resumed after restart", "session", kept.ID)
	}
	return t, nil
}

func (t *Tracker) appMin(appID string) time.Duration { return t.cfg.MinPlayedByApp[appID] }

func (t *Tracker) emit(e Event) {
	t.log.Info("session "+string(e.Kind), "session", e.Session, "reason", e.Reason)
	if t.OnEvent != nil {
		t.OnEvent(e)
	}
}

func (t *Tracker) close(ctx context.Context, s *model.Session, why string) error {
	out, err := t.st.CloseSession(ctx, s.ID, t.cfg.MinPlayed, t.appMin(s.App.ID))
	if err != nil {
		return err
	}
	t.prevPlaying, t.leftPlayer = false, false
	if out != store.NotOpen {
		t.emit(Event{Kind: Ended, Session: s.ID, Reason: why, Outcome: out})
	}
	return nil
}

// Observe applies one observation and returns the device's open session
// afterwards (nil if none).
func (t *Tracker) Observe(ctx context.Context, o model.Observation) (*model.Session, error) {
	sess, err := t.observe(ctx, o)
	t.lastMu.Lock()
	t.lastObs, t.lastSess = o, sess
	t.lastMu.Unlock()
	return sess, err
}

// Last is the latest observation and the open session after it (nil if
// none): what plays on the device now, for the Discord status.
func (t *Tracker) Last() (model.Observation, *model.Session) {
	t.lastMu.Lock()
	defer t.lastMu.Unlock()
	return t.lastObs, t.lastSess
}

func (t *Tracker) observe(ctx context.Context, o model.Observation) (*model.Session, error) {
	now := o.At
	var gap time.Duration
	if !t.lastAt.IsZero() {
		gap = now.Sub(t.lastAt)
	}
	t.lastAt = now
	sess, err := t.st.OpenSession(ctx, t.dev.ID)
	if err != nil {
		return nil, err
	}

	// No recorded app in front: tolerated for a while (app switches, drops).
	if o.State == model.StateOff || o.App.ID == "" || t.cfg.ExcludeApps[o.App.ID] {
		t.prevPlaying = false
		t.leftPlayer = sess != nil // leaving the app also leaves the player
		if t.idleSince.IsZero() {
			t.idleSince = now
		}
		// MiSalaTV's app on the box cannot say what is in front: an app back
		// in its menus, its player gone, reads as no app at all.
		if sess != nil && o.State == model.StateIdle && o.App.ID == "" && t.blank.IsZero() {
			t.blank = now
		}
		if sess != nil && now.Sub(t.idleSince) > t.cfg.CloseGrace {
			return nil, t.close(ctx, sess, "no streaming app")
		}
		return sess, nil
	}
	t.idleSince = time.Time{}

	playing := o.State == model.StatePlaying
	if sess != nil && sess.App.ID != o.App.ID {
		if err := t.close(ctx, sess, "switched to "+o.App.Name); err != nil {
			return nil, err
		}
		sess = nil
	}
	// New content in the same app. Only after going back to the menu, unless
	// the media id is a title: credits, ads and autoplay change other ids
	// without being new content (autoplay has its own split, "next episode").
	// An app that publishes no title (Prime says only "PrimeVideo") shows
	// new content only by taking its player down: playing again after that
	// is a new viewing (LuLaRich, then The Odyssey, read as one session).
	if sess != nil && playing && t.playerDown && o.MediaID == "" && sess.MediaID == "" {
		if err := t.close(ctx, sess, "new content"); err != nil {
			return nil, err
		}
		sess = nil
	}
	if sess != nil && playing && !t.blank.IsZero() {
		if sess, err = t.afterBlank(ctx, sess, o, now.Sub(t.blank)); err != nil {
			return nil, err
		}
	}
	if playing || sess == nil {
		t.blank = time.Time{}
	}
	if sess != nil && playing {
		if sess, err = t.backWhereItWas(ctx, sess, o, now); err != nil {
			return nil, err
		}
	}
	if sess != nil && o.State == model.StateIdle {
		t.playerDown = true // the app in front, its player gone
	} else if playing {
		t.playerDown = false
	}
	if sess != nil && o.MediaID != "" && o.MediaID != sess.MediaID {
		if sess.MediaID != "" && (t.leftPlayer || t.dev.TitleMediaIDs) {
			if err := t.close(ctx, sess, "new content"); err != nil {
				return nil, err
			}
			sess = nil
		} else if err := t.st.SetMedia(ctx, sess.ID, o.MediaID); err != nil {
			return nil, err
		}
	}
	if o.MediaID != "" {
		t.leftPlayer = false
	} else if sess != nil {
		t.leftPlayer = true
	}

	if sess == nil {
		if !playing {
			return nil, nil
		}
		if t.dev.TitleMediaIDs && o.MediaID != "" {
			if sess, err = t.st.ReopenRecent(ctx, t.dev.ID, o.App.ID, o.MediaID, t.cfg.ReopenWithin, now); err != nil {
				return nil, err
			}
			if sess != nil {
				t.emit(Event{Kind: Resumed, Session: sess.ID, Reason: "same title"})
			}
		}
		if sess == nil && t.finished != 0 && o.Position != nil && (*o.Position-t.finishedAt).Abs() < time.Minute {
			// Paused at the end and taken as finished, but it goes on. Not
			// when it was hidden or deleted meanwhile.
			if last, err := t.st.Session(ctx, t.finished); err == nil && last != nil && last.Hidden == model.Shown && last.App.ID == o.App.ID {
				if sess, err = t.st.ReopenRecent(ctx, t.dev.ID, o.App.ID, last.MediaID, t.cfg.PauseTimeout, now); err != nil {
					return nil, err
				}
				if sess != nil {
					t.emit(Event{Kind: Resumed, Session: sess.ID, Reason: "went on after the end"})
				}
			}
		}
		if sess == nil && o.Elapsed != nil && *o.Elapsed > sameSound {
			// Its sound has not stopped since before the last session here
			// ended: the same playback, lost for a moment (a restart that
			// took over a minute cut An Honest Liar in two, 2026-12-22).
			if sess, err = t.st.ReopenRecent(ctx, t.dev.ID, o.App.ID, o.MediaID, *o.Elapsed-sameSound, now); err != nil {
				return nil, err
			}
			if sess != nil {
				t.emit(Event{Kind: Resumed, Session: sess.ID, Reason: "same playback"})
			}
		}
		t.finished = 0
		if sess == nil {
			if sess, err = t.st.StartSession(ctx, t.dev.ID, o.App, o.MediaID, now); err != nil {
				return nil, err
			}
			t.emit(Event{Kind: Opened, Session: sess.ID})
			if t.left != 0 && t.leftTo == 0 {
				t.leftTo = sess.ID
			}
		}
		t.prevPlaying = false // the interval before this one was not playback
	}

	if o.Hint.Title != "" && (sess.Hint.Title == "" || finer(o.Hint, sess.Hint)) {
		if err := t.st.SetHint(ctx, sess.ID, o.Hint); err != nil {
			return nil, err
		}
	}
	if o.Position != nil {
		if t.startPos == nil {
			t.startPos = map[int64]time.Duration{}
		}
		if _, ok := t.startPos[sess.ID]; !ok {
			t.startPos[sess.ID] = *o.Position // where this session picked the title up
		}
	}
	// The last position while playing, not the last one read: between two
	// episodes Disney+ shows a pause or loading screen that already gives
	// the next one's start, and the jump back must still be seen.
	if playing && o.Position != nil && !o.PositionUnsure && t.Next != nil {
		prev, ok := t.playPos[sess.ID]
		if !ok && sess.LivePosition != nil && sess.Position != nil { // not an estimate
			// MiSalaTV restarted: the last sample may already be the next
			// episode's start (a paused screen); the furthest point is
			// where playing reached
			prev, ok = *sess.LivePosition, true
			if *sess.Position > prev {
				prev = *sess.Position
			}
		}
		if ok && sess.Played < leftover && prev-*o.Position > time.Minute {
			// The new title came with the place of the one before (Plezy,
			// 2026-12-11): this one starts here, and got no further.
			if err := t.st.ResetPosition(ctx, sess.ID, *o.Position); err != nil {
				return nil, err
			}
			t.startPos[sess.ID] = *o.Position
		} else if ok && !t.sameEpisode(ctx, sess, o.Hint) {
			if next := t.autoplay(ctx, sess, prev, *o.Position, now); next != nil {
				sess = next
			}
		}
	}
	if playing && o.Position != nil && !o.PositionUnsure {
		if t.playPos == nil {
			t.playPos = map[int64]time.Duration{}
		}
		t.playPos[sess.ID] = *o.Position
	}
	if playing && o.HeldAt != nil && sess.LivePosition != nil && *sess.LivePosition >= *o.HeldAt && sess.Played < *o.HeldAt {
		// The last sample was that same held end (Tubi going on to the next
		// episode, before that was told apart): what it has played is the
		// nearest place there is. Shown only, like any live position.
		if err := t.st.SetLivePosition(ctx, sess.ID, sess.Played); err != nil {
			return nil, err
		}
		sess.LivePosition = &sess.Played
	}
	if o.Position != nil {
		set := t.st.SetPosition
		if o.PositionUnsure {
			set = t.st.SetLivePosition // not the furthest point: the send counts that
		}
		if err := set(ctx, sess.ID, *o.Position); err != nil {
			return nil, err
		}
	}
	if sess.ID != t.hdrFor {
		// a range belongs to the video it was seen in: Hope's HDR10 is not
		// the HBO episode's that plays next (2026-12-10)
		t.hdr, t.hdrFor, t.sdr = "", sess.ID, false
	}
	if o.Video != nil {
		if o.Video.Width > 0 {
			if err := t.st.SetVideo(ctx, sess.ID, *o.Video); err != nil {
				return nil, err
			}
		}
		switch {
		case o.Video.HDR != "":
			t.hdr, t.sdr = o.Video.HDR, false
		case o.Video.Width > 0:
			t.hdr, t.sdr = "", true // a picture read without a range is SDR
		}
		if o.Video.HDR != "" || o.Video.Width > 0 {
			// The open card follows the stream. A range counted longest
			// would hide HDR behind minutes read as SDR before the kernel
			// log was available. Closing settles to the longest.
			shown := o.Video.HDR
			if strings.EqualFold(shown, store.SDR) {
				shown = ""
			}
			if err := t.st.SetHDR(ctx, sess.ID, shown); err != nil {
				return nil, err
			}
		}
		if o.Video.Audio != "" && playing {
			if err := t.st.SetAudio(ctx, sess.ID, *o.Video); err != nil {
				return nil, err
			}
		}
	}

	if playing {
		var add time.Duration
		if t.prevPlaying && gap > 0 && gap <= t.cfg.MaxGap && !o.Ad {
			add = gap // an ad break is not watching
		}
		if err := t.st.Touch(ctx, sess.ID, now, add, true); err != nil {
			return nil, err
		}
		// Prime on a phone publishes its position now and then, else -1:
		// while it plays without one, the last sample moves on with it, so
		// "now playing" does not sit at that sample (2026-12-10)
		if o.Position == nil && add > 0 && sess.LivePosition != nil {
			next := *sess.LivePosition + add
			over := false
			if o.Elapsed != nil && sess.Position == nil {
				// an estimate past the title's length was wrong (it was
				// started over, or ads went unseen): no place, then
				_, total, _, ok, err := t.st.LeftAt(ctx, sess.ID, sess.StartedAt)
				if err != nil {
					return nil, err
				}
				over = ok && next >= total
			}
			if over {
				if err := t.st.ClearLivePosition(ctx, sess.ID); err != nil {
					return nil, err
				}
			} else if err := t.st.SetLivePosition(ctx, sess.ID, next); err != nil {
				return nil, err
			}
		}
		if o.Elapsed != nil && o.Position == nil && sess.LivePosition == nil {
			if err := t.estimate(ctx, sess, *o.Elapsed, o.AdTime, now); err != nil {
				return nil, err
			}
		}
		if r := t.hdr; add > 0 && (r != "" || t.sdr) {
			if r == "" {
				r = store.SDR
			}
			if err := t.st.AddHDRTime(ctx, sess.ID, r, add); err != nil {
				return nil, err
			}
		}
	} else if now.Sub(sess.LastPlayAt) > t.cfg.PauseTimeout {
		return nil, t.close(ctx, sess, "inactive")
	} else if at, ok := t.atEnd(ctx, sess, o); ok && now.Sub(sess.LastPlayAt) > t.cfg.CloseGrace {
		// Over, though the app says paused: Prime sits on its last frame, or
		// on what to watch next, for as long as nobody touches the remote.
		if err := t.close(ctx, sess, "finished"); err != nil {
			return nil, err
		}
		t.finished, t.finishedAt = sess.ID, at
		return nil, nil
	} else if o.State == model.StateIdle && now.Sub(sess.LastPlayAt) > t.cfg.StopTimeout {
		// Stopped, not paused: the app took its player down (Prime's state 0,
		// no metadata) and sits in its menus. Paused keeps the long timeout.
		return nil, t.close(ctx, sess, "stopped")
	} else if err := t.st.Touch(ctx, sess.ID, now, 0, false); err != nil {
		return nil, err
	}
	t.prevPlaying = playing
	return t.st.Session(ctx, sess.ID)
}

// samePlace is how near two places in a title are the same playback.
const samePlace = time.Minute

// autoplayGap is the longest an app takes its player down between an episode
// and the next one it plays by itself; longer is someone in its menus.
const autoplayGap = 15 * time.Second

// place is where the session was playing last, as the app said it.
func (t *Tracker) place(sess *model.Session) (time.Duration, bool) {
	if at, ok := t.playPos[sess.ID]; ok {
		return at, true
	}
	if sess.Position != nil && sess.LivePosition != nil { // not an estimate
		return *sess.LivePosition, true
	}
	return 0, false
}

// afterBlank decides what plays once the player is back in an app that says
// no titles: the same one at the same place, the next episode after a short
// gap, or else something new. Netflix went from one profile's episode to
// another profile's title so, 25 s apart: it kept the first one's name, was
// marked watched and went on to its next episode (2026-12-28).
func (t *Tracker) afterBlank(ctx context.Context, sess *model.Session, o model.Observation, gap time.Duration) (*model.Session, error) {
	if o.MediaID != "" || sess.MediaID != "" || o.Position == nil || o.PositionUnsure {
		return sess, nil
	}
	at, ok := t.place(sess)
	if !ok || (*o.Position-at).Abs() < samePlace {
		return sess, nil
	}
	if gap <= autoplayGap && t.Next != nil {
		if next := t.autoplay(ctx, sess, at, *o.Position, o.At); next != nil {
			return next, nil
		}
	}
	if err := t.close(ctx, sess, "new content"); err != nil {
		return nil, err
	}
	t.left, t.leftAt, t.leftTo = sess.ID, at, 0
	return nil, nil
}

// backWhereItWas takes the session left by afterBlank up again when the one
// opened then turns out to play from the same place: a title picked up again
// says it is at zero until it has loaded.
func (t *Tracker) backWhereItWas(ctx context.Context, sess *model.Session, o model.Observation, now time.Time) (*model.Session, error) {
	if t.left == 0 {
		return sess, nil
	}
	if sess.ID != t.leftTo || sess.Played >= t.cfg.MinPlayed || o.MediaID != "" {
		t.left, t.leftTo = 0, 0
		return sess, nil
	}
	if o.Position == nil || o.PositionUnsure || (*o.Position-t.leftAt).Abs() >= samePlace {
		return sess, nil
	}
	was := t.left
	t.left, t.leftTo = 0, 0
	if items, err := t.st.Items(ctx, sess.ID); err != nil || len(items) > 0 {
		return sess, err
	}
	old, err := t.st.Session(ctx, was)
	if err != nil || old.Open || old.Hidden != model.Shown {
		return sess, nil // deleted or hidden meanwhile
	}
	if err := t.close(ctx, sess, "same title as before"); err != nil {
		return nil, err
	}
	if old, err = t.st.ReopenRecent(ctx, t.dev.ID, o.App.ID, old.MediaID, t.cfg.PauseTimeout, now); err != nil || old == nil {
		return nil, err
	}
	t.emit(Event{Kind: Resumed, Session: old.ID, Reason: "same title"})
	return old, nil
}

// endMargin is how little may be left when a pause is the end: lengths are
// whole minutes, and apps stop before the last of the credits.
const endMargin = 2 * time.Minute

// estimate gives a session of an app that says no place in the title a
// likely one, once it is identified: where you left it the last time, plus
// what has played since. Only a live position: shown as an estimate, moved on
// as it plays, and never the furthest point the sends count. ads is how much
// of the sound going was ads.
func (t *Tracker) estimate(ctx context.Context, sess *model.Session, elapsed, ads time.Duration, now time.Time) error {
	// The sound began before MiSalaTV noticed: that counts too, unless it
	// goes back into another viewing or past this title's length.
	if elapsed > sess.Played {
		began := now.Add(-elapsed)
		left, total, other, ok, err := t.st.LeftAt(ctx, sess.ID, began)
		if err != nil || !ok {
			return err
		}
		if place := left + elapsed - ads; !began.Before(other) {
			if place < total {
				return t.st.SetLivePosition(ctx, sess.ID, place)
			}
			return nil
		}
	}
	left, total, _, ok, err := t.st.LeftAt(ctx, sess.ID, sess.StartedAt)
	if err != nil || !ok || left+sess.Played >= total {
		return err // past its length it was started over, or jumped: no telling where it is
	}
	return t.st.SetLivePosition(ctx, sess.ID, left+sess.Played)
}

// sameSound is how long before a session's end its sound must have begun to
// be the one still going.
const sameSound = 30 * time.Second

// atEnd tells a title paused at its very end, and where. Only with a length
// that is known: the app's own, or the identified title's.
func (t *Tracker) atEnd(ctx context.Context, sess *model.Session, o model.Observation) (time.Duration, bool) {
	if o.State != model.StatePaused || o.PositionUnsure || o.Ad {
		return 0, false
	}
	pos := o.Position
	if pos == nil && sess.Position != nil { // an estimate alone ends nothing
		pos = sess.LivePosition
	}
	if pos == nil {
		return 0, false
	}
	var total time.Duration
	if o.Duration != nil && *o.Duration >= time.Minute {
		total = *o.Duration
	} else if items, err := t.st.Items(ctx, sess.ID); err == nil && len(items) > 0 {
		if it := items[len(items)-1]; !it.RuntimeEstimated && !it.Guessed {
			total = time.Duration(it.RuntimeMinutes) * time.Minute
		}
	}
	return *pos, total > 0 && total-*pos <= min(endMargin, total/10)
}

// unknownRuntimeMin is how much of an episode with no known length must be
// played straight through for a jump back to the start to be the next one.
const unknownRuntimeMin = 15 * time.Minute

// leftover is how little a session has played when the position it started
// with can still be the one of the title before.
const leftover = 15 * time.Second

// seasonOnly is a subtitle that says only the season ("Temporada 1"): the
// title over it is the show's, the same for all its episodes.
var seasonOnly = regexp.MustCompile(`(?i)^\s*(season|temporada|saison|staffel|stagione|series|s)\s*\.?\s*\d+\s*$`)

// sameEpisode: the app's title names the episode this session already is,
// so a jump back to the start is not the next one. An app that gives both a
// title and the show's name ("Water / Infamia") names each episode: while
// that title stays, it is the same one, whatever others call it ("Agua").
func (t *Tracker) sameEpisode(ctx context.Context, sess *model.Session, h model.Hint) bool {
	if h.Title == "" {
		return false
	}
	if h.Subtitle != "" && h.Title == sess.Hint.Title && h.Subtitle == sess.Hint.Subtitle && !seasonOnly.MatchString(h.Subtitle) {
		return true
	}
	items, err := t.st.Items(ctx, sess.ID)
	return err == nil && len(items) > 0 && strings.EqualFold(items[len(items)-1].EpisodeTitle, h.Title)
}

// autoplay splits the session onto the next episode when the app moved on
// by itself, which only a real position shows (Android TV): the identified
// episode was past 80 % of its runtime and playback restarted near zero.
// It returns the new session, or nil when nothing changed. Failures (TMDB
// down) are logged and leave the session as it is; the dashboard's "next
// episode" button does the same by hand.
func (t *Tracker) autoplay(ctx context.Context, sess *model.Session, prev, pos time.Duration, now time.Time) *model.Session {
	if pos >= 5*time.Minute || prev-pos < 10*time.Minute {
		return nil
	}
	items, err := t.st.Items(ctx, sess.ID)
	if err != nil || len(items) == 0 {
		return nil
	}
	cur := items[len(items)-1]
	if cur.Kind != model.KindEpisode {
		return nil
	}
	// A guessed episode is checked against where it ended: when only one
	// episode's length fits that point and it is another, it was that one.
	if cur.Guessed && t.Fit != nil {
		if fit, ok := t.Fit(ctx, cur, prev); ok {
			fit.Guessed = true // still confirmed by being watched from the start
			if err := t.st.Identify(ctx, sess.ID, []model.Item{fit}, t.Sinks, now); err != nil {
				t.log.Warn("autoplay: fit not saved", "session", sess.ID, "err", err)
			} else {
				t.log.Info("guessed episode corrected by where it ended", "session", sess.ID,
					"was", fmt.Sprintf("S%dE%d", cur.Season, cur.Episode), "now", fmt.Sprintf("S%dE%d", fit.Season, fit.Episode), "ended", prev)
				cur = fit
			}
		}
	}
	runtime := time.Duration(cur.RuntimeMinutes) * time.Minute
	if runtime == 0 || cur.RuntimeEstimated {
		// No length anywhere (a show new on Disney+): a quarter hour and
		// more played straight through, then back to the start, is the app
		// moving on; a rewind to the start is undone on the dashboard.
		continuous := prev-t.startPos[sess.ID] <= sess.Played*5/4+time.Minute
		if prev < unknownRuntimeMin || sess.Played < unknownRuntimeMin || !continuous {
			return nil
		}
		runtime = prev
	} else if prev < runtime*8/10 {
		return nil
	}
	// Real watching, not a skip to the end: Netflix can jump back to an
	// earlier episode while you are away, and seeking that one to its end
	// must not look like this episode finishing.
	// Picking the episode up again counts: the position went from where this
	// session started to the end by playing, not by seeking.
	continuous := prev-t.startPos[sess.ID] <= sess.Played*5/4+time.Minute
	if sess.Played < runtime/2 && !continuous {
		t.log.Info("position jumped back but little was played: not the next episode",
			"session", sess.ID, "from", prev, "to", pos, "played", sess.Played)
		return nil
	}
	next, err := t.Next(ctx, cur)
	if err != nil {
		t.log.Warn("autoplay: no next episode", "session", sess.ID, "err", err)
		return nil
	}
	ns, err := t.st.SplitNext(ctx, sess.ID, next, t.Sinks, now)
	if err != nil {
		t.log.Warn("autoplay: split failed", "session", sess.ID, "err", err)
		return nil
	}
	t.emit(Event{Kind: AutoNext, Session: ns.ID, Reason: fmt.Sprintf("S%dE%d", next.Season, next.Episode)})
	return ns
}

// finer: the same title said more exactly, as a page says it once it has
// loaded: "Rocketman" then "Rocketman (2019)", or now with its episode.
// Nothing else is put in place of the first title.
func finer(now, was model.Hint) bool {
	if was.Episode == 0 && now.Episode > 0 && (strings.HasPrefix(now.Title, was.Title) || strings.HasPrefix(was.Title, now.Title)) {
		return true // "Show, capítulo 1 temporada 1" read as the show's S1 E1
	}
	if now.Title == was.Title && now.Season == was.Season && now.Episode == was.Episode {
		return len(was.People) == 0 && len(now.People) > 0 // who made it, said later
	}
	if !strings.HasPrefix(now.Title, was.Title) {
		return false
	}
	return now.Episode == was.Episode && now.Season == was.Season && reYearTail.MatchString(now.Title[len(was.Title):])
}

var reYearTail = regexp.MustCompile(`^ \((?:19|20)\d\d\)$`)
