package androidtv

import (
	"context"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Snapshot is the box's state: what `dumpsys` says over ADB, or what
// MiSalaTV's own app on the box reads from Android (MediaSessionManager,
// with notification access) and reports. Both go through the same rules.
type Snapshot struct {
	Awake bool `json:"awake"` // the screen is on (PowerManager.isInteractive)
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
}

// Local is the box MiSalaTV runs on, as its app reports it: no ADB, no
// "Allow USB debugging". The app calls Report on every change and every
// few seconds; a box that stops reporting for staleAfter reads as off.
type Local struct {
	DeviceID int64
	in       chan Snapshot
}

const staleAfter = 30 * time.Second

// NewLocal makes the source for this box.
func NewLocal(deviceID int64) *Local {
	return &Local{DeviceID: deviceID, in: make(chan Snapshot, 1)}
}

// Kind implements source.Source.
func (l *Local) Kind() string { return "androidtv" }

// Report hands the box's state over; the latest one wins.
func (l *Local) Report(s Snapshot) {
	for {
		select {
		case l.in <- s:
			return
		default:
		}
		select {
		case <-l.in: // drop the one not read yet
		default:
		}
	}
}

// Run implements source.Source: one observation per report, and off when
// the app stops reporting.
func (l *Local) Run(ctx context.Context, emit func(model.Observation)) error {
	r := &reader{seenCodecs: map[string]bool{}}
	stale := time.NewTimer(staleAfter)
	defer stale.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-stale.C:
			emit(model.Observation{DeviceID: l.DeviceID, At: time.Now(), State: model.StateOff})
			stale.Reset(staleAfter)
		case s := <-l.in:
			o := model.Observation{DeviceID: l.DeviceID, At: time.Now()}
			r.rebase(&o, applySnapshot(s, &o))
			emit(o)
			stale.Reset(staleAfter)
		}
	}
}
