package androidtv

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Snapshot is the box's state: what `dumpsys` says over ADB, or what
// MiSalaTV's own app on the box reads from Android (MediaSessionManager,
// with notification access) and reports. Both go through the same rules.
type Snapshot struct {
	// At is when it was taken (Unix ms); 0 = now. The app keeps what it
	// reads while MiSalaTV's computer is off and hands it over later.
	At    int64 `json:"at,omitempty"`
	Awake bool  `json:"awake"` // the screen is on (PowerManager.isInteractive)
	// Front is the package of the app in front; "" when the platform does
	// not say (the app on the box without usage access): then the app with
	// a playing session, else a paused one.
	Front    string    `json:"front,omitempty"`
	UptimeMS float64   `json:"uptime_ms"` // SystemClock.elapsedRealtime, the clock of Session.Updated
	Sessions []Session `json:"sessions"`
}

// Session is one media session (MediaController).
type Session struct {
	Package string `json:"package"`
	// State is PlaybackState's: 3 playing, 2 paused, 6 buffering, 1 stopped.
	State    int     `json:"state"`
	Position float64 `json:"position"` // ms at Updated; -1 unknown
	Speed    float64 `json:"speed"`
	Updated  float64 `json:"updated"` // elapsedRealtime of Position, ms
	Actions  int64   `json:"actions"` // PlaybackState actions; -1 unknown
	Title    string  `json:"title,omitempty"`
	Subtitle string  `json:"subtitle,omitempty"`
	// Tag is the session's own name (MediaController.getTag): Prime's
	// phone app makes a player session per playback, its tag ending in a
	// new id, while it publishes no title.
	Tag string `json:"tag,omitempty"`
}

// Local is what MiSalaTV's app on a TV reports: the TV MiSalaTV runs on
// (inside the app), or a box whose app sends here (then the ADB Source
// steps aside while it reports). The app reports on every change and every
// few seconds.
type Local struct {
	DeviceID int64
	// OffWhenSilent: the TV reads as off when the app stops reporting for
	// staleAfter (it is the only way to know the TV). Without it, silence
	// just ends the app's turn (ADB takes over).
	OffWhenSilent bool
	in            chan Snapshot
	last          atomic.Int64 // when the latest report arrived (Unix ns)
}

const staleAfter = 30 * time.Second

// NewLocal makes the source for the TV MiSalaTV runs on.
func NewLocal(deviceID int64) *Local {
	return &Local{DeviceID: deviceID, OffWhenSilent: true, in: make(chan Snapshot, 64)}
}

// Kind implements source.Source.
func (l *Local) Kind() string { return "androidtv" }

// Report hands over the TV's state now; if the reader is behind, the
// oldest waiting state gives way.
func (l *Local) Report(s Snapshot) {
	l.last.Store(time.Now().UnixNano())
	for {
		select {
		case l.in <- s:
			return
		default:
		}
		select {
		case <-l.in:
		default:
		}
	}
}

// Feed hands over states in order, none dropped (what the app kept while
// this computer was off), waiting for the reader.
func (l *Local) Feed(ctx context.Context, snaps []Snapshot) error {
	for _, s := range snaps {
		l.last.Store(time.Now().UnixNano())
		select {
		case l.in <- s:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Recent says the app reported within staleAfter: it has the TV.
func (l *Local) Recent() bool {
	t := l.last.Load()
	return t != 0 && time.Since(time.Unix(0, t)) < staleAfter
}

// Run implements source.Source: one observation per report, at the time it
// was taken.
func (l *Local) Run(ctx context.Context, emit func(model.Observation)) error {
	r := &reader{seenCodecs: map[string]bool{}}
	stale := time.NewTimer(staleAfter)
	defer stale.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-stale.C:
			if l.OffWhenSilent {
				emit(model.Observation{DeviceID: l.DeviceID, At: time.Now(), State: model.StateOff})
			}
			stale.Reset(staleAfter)
		case s := <-l.in:
			at := time.Now()
			if s.At > 0 && s.At < at.UnixMilli() {
				at = time.UnixMilli(s.At)
			}
			o := model.Observation{DeviceID: l.DeviceID, At: at}
			r.rebase(&o, applySnapshot(s, &o))
			emit(o)
			stale.Reset(staleAfter)
		}
	}
}
