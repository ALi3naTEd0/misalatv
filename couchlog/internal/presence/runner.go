package presence

import (
	"log/slog"
	"time"
)

// DefaultClientID is Couchlog's own Discord application, put into release
// builds at compile time (-ldflags "-X .../presence.DefaultClientID=...").
var DefaultClientID = "1577219147245424691"

// Runner keeps Discord showing what plays: it sends a status only when it
// changes (or after a seek), and reconnects when Discord comes back.
type Runner struct {
	ClientID string
	// DryRun logs the status instead of sending it (the parallel run,
	// while tvpresence owns your Discord status).
	DryRun bool
	Log    *slog.Logger

	conn      *Conn
	retryAt   time.Time
	lastKey   string
	lastStart int64 // the shown activity's start, Unix seconds (0 = none)
}

func key(a *Activity) string {
	if a == nil {
		return ""
	}
	k := a.Line()
	if a.Assets != nil {
		k += "|" + a.Assets.LargeImage
	}
	if a.Timestamps != nil {
		k += "|timed"
	}
	return k
}

// seekTolerance is how far the start may drift before the status is sent
// again: sources update the position in steps (Plex every ~10 s), so the
// start computed from it wobbles by seconds; a seek moves it by more.
const seekTolerance = 30

func startOf(a *Activity) int64 {
	if a == nil || a.Timestamps == nil {
		return 0
	}
	return a.Timestamps.Start
}

// Show updates the status for what plays now (nil clears it).
func (r *Runner) Show(n *Now, now time.Time) {
	a := Build(n, now)
	k, start := key(a), startOf(a)
	if k == r.lastKey && abs(start-r.lastStart) <= seekTolerance {
		return
	}
	if r.DryRun {
		r.lastKey, r.lastStart = k, start
		r.Log.Info("presence (dry run)", "status", a.Line())
		return
	}
	if r.conn == nil {
		if now.Before(r.retryAt) {
			return
		}
		c, err := Dial(r.ClientID)
		if err != nil {
			r.retryAt = now.Add(30 * time.Second)
			r.Log.Debug("Discord unavailable", "err", err)
			return
		}
		r.conn = c
		r.Log.Info("connected to Discord")
	}
	if err := r.conn.SetActivity(a); err != nil {
		r.Log.Warn("Discord status", "err", err)
		r.conn.Close()
		r.conn, r.lastKey = nil, ""
		return
	}
	r.lastKey, r.lastStart = k, start
	r.Log.Info("presence", "status", a.Line())
}

// Close clears the status and disconnects.
func (r *Runner) Close() {
	if r.conn != nil {
		r.conn.Close()
		r.conn = nil
	}
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
