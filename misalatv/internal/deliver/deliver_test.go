package deliver

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/source"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// memSink is a destination in memory: has = already in your history.
type memSink struct {
	has             map[int]bool // by TMDB id
	pushed, removed []int64
	checked         int
}

func (m *memSink) Name() string { return "trakt" }
func (m *memSink) Check(_ context.Context, es []sink.Entry) ([]sink.Result, error) {
	var out []sink.Result
	for _, e := range es {
		m.checked++
		st := model.Ready
		if m.has[e.Item.TMDB] {
			st = model.Added
		}
		out = append(out, sink.Result{ItemID: e.Item.ID, Status: st})
	}
	return out, nil
}
func (m *memSink) Push(_ context.Context, es []sink.Entry) ([]sink.Result, error) {
	var out []sink.Result
	for _, e := range es {
		m.pushed = append(m.pushed, e.Item.ID)
		out = append(out, sink.Result{ItemID: e.Item.ID, Status: model.Added})
	}
	return out, nil
}
func (m *memSink) Remove(_ context.Context, es []sink.Entry) ([]sink.Result, error) {
	var out []sink.Result
	for _, e := range es {
		m.removed = append(m.removed, e.Item.ID)
		out = append(out, sink.Result{ItemID: e.Item.ID, Status: model.Removed})
	}
	return out, nil
}

var t0 = time.Now().Add(-3 * time.Hour)

type rig struct {
	t   *testing.T
	ctx context.Context
	st  *store.Store
	box int64
	px  int64
}

func newRig(t *testing.T) *rig {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	px, _ := st.EnsureDevice(ctx, store.LocalUserID, "plex", "Plex", "")
	return &rig{t, ctx, st, box, px}
}

// tvSession plays minutes of a title with the given runtime.
func (r *rig) tvSession(tmdb, runtime, minutes int, estimated bool) int64 {
	s, _ := r.st.StartSession(r.ctx, r.box, model.App{ID: "com.netflix.ninja"}, "", t0)
	r.st.Touch(r.ctx, s.ID, t0.Add(time.Duration(minutes)*time.Minute), time.Duration(minutes)*time.Minute, true)
	r.st.CloseSession(r.ctx, s.ID, 0, 0)
	r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "m", TMDB: tmdb},
		RuntimeMinutes: runtime, RuntimeEstimated: estimated}}, []string{"trakt"}, t0)
	its, _ := r.st.Items(r.ctx, s.ID)
	return its[0].ID
}

func (r *rig) status(id int64) model.DeliveryStatus {
	d, err := r.st.DeliveryOf(r.ctx, id, "trakt")
	if err != nil {
		r.t.Fatal(err)
	}
	return d.Status
}

func TestRules(t *testing.T) {
	r := newRig(t)
	full := r.tvSession(1, 100, 95, false)    // watched: sent
	half := r.tvSession(2, 100, 50, false)    // half: waits
	est := r.tvSession(3, 100, 100, true)     // estimated runtime: waits
	already := r.tvSession(4, 100, 90, false) // already in your history: marked, not sent
	r.st.AddPlay(r.ctx, source.Play{SourceKey: "p1", DeviceID: r.px, StartedAt: t0, EndedAt: t0.Add(time.Minute),
		Identity: model.Identity{Kind: model.KindMovie, Title: "p", TMDB: 5}}, "plex", "Plex", []string{"trakt"}, t0)
	m := &memSink{has: map[int]bool{4: true}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	if _, err := d.Run(r.ctx); err != nil {
		t.Fatal(err)
	}
	if r.status(full) != model.Added || r.status(already) != model.Added || r.status(half) != model.Pending || r.status(est) != model.Pending {
		t.Errorf("statuses full=%s already=%s half=%s est=%s", r.status(full), r.status(already), r.status(half), r.status(est))
	}
	if len(m.pushed) != 2 { // full + the Plex play (Plex is sent as it is)
		t.Errorf("pushed %v", m.pushed)
	}
	del, _ := r.st.DeliveryOf(r.ctx, half, "trakt")
	if del.Error == "" {
		t.Error("no note on the half-watched session")
	}
	// A second run sends nothing again.
	before := len(m.pushed)
	d.Run(r.ctx)
	if len(m.pushed) != before {
		t.Errorf("sent twice: %v", m.pushed)
	}
}

func TestReadOnlyOnlyChecks(t *testing.T) {
	r := newRig(t)
	sent := r.tvSession(1, 100, 95, false)
	notYet := r.tvSession(2, 100, 95, false)
	m := &memSink{has: map[int]bool{1: true}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}, ReadOnly: true}
	d.Run(r.ctx)
	if r.status(sent) != model.Added || r.status(notYet) != model.Ready || len(m.pushed) != 0 {
		t.Errorf("sent=%s notYet=%s pushed=%v", r.status(sent), r.status(notYet), m.pushed)
	}
	// Later the other app sends it: the next check marks it.
	m.has[2] = true
	d.Run(r.ctx)
	if r.status(notYet) != model.Added || len(m.pushed) != 0 {
		t.Errorf("after: %s pushed %v", r.status(notYet), m.pushed)
	}
}

func TestCorrectionIsTakenOut(t *testing.T) {
	r := newRig(t)
	wrong := r.tvSession(1, 100, 95, false)
	m := &memSink{has: map[int]bool{}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	d.Run(r.ctx) // sends the wrong one
	var sid int64
	r.st.DB().QueryRow("SELECT session_id FROM items WHERE id = ?", wrong).Scan(&sid)
	r.st.Identify(r.ctx, sid, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "right", TMDB: 9}, RuntimeMinutes: 100}}, []string{"trakt"}, time.Now())
	d.Run(r.ctx)
	if len(m.removed) != 1 || m.removed[0] != wrong || len(m.pushed) != 1 {
		t.Errorf("removed %v pushed %v, want the wrong one out before anything is sent", m.removed, m.pushed)
	}
	d.Run(r.ctx)
	if len(m.pushed) != 2 {
		t.Errorf("pushed %v, want the wrong one then the right one", m.pushed)
	}
	var n int
	r.st.DB().QueryRow("SELECT COUNT(*) FROM items WHERE id = ?", wrong).Scan(&n)
	if n != 0 {
		t.Error("replaced item kept after its removal")
	}
}

// Crime in Progress S1E4 (2026-12-11): an episode taken for the next one was
// sent; a few seconds of the real one then showed as "already there". With
// the wrong one hidden and taken out, the real viewing goes out.
func TestRealViewingGoesOutAfterAWrongOneIsHidden(t *testing.T) {
	r := newRig(t)
	ep := func(startMin, sec int) (int64, int64) {
		played := time.Duration(sec) * time.Second
		s, _ := r.st.StartSession(r.ctx, r.box, model.App{ID: "plex"}, "", t0.Add(time.Duration(startMin)*time.Minute))
		r.st.Touch(r.ctx, s.ID, s.StartedAt.Add(played), played, true)
		r.st.SetPosition(r.ctx, s.ID, played)
		r.st.CloseSession(r.ctx, s.ID, 0, 0)
		r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "s", TMDB: 9, Season: 1, Episode: 4}, RuntimeMinutes: 41}}, []string{"trakt"}, t0)
		its, _ := r.st.Items(r.ctx, s.ID)
		return s.ID, its[0].ID
	}
	m := &memSink{has: map[int]bool{}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	wrongSession, wrong := ep(0, 43*60)
	d.Run(r.ctx)
	m.has[9] = true
	_, start := ep(62, 9)
	d.Run(r.ctx)
	if r.status(wrong) != model.Added || r.status(start) != model.Added {
		t.Fatalf("wrong=%s start=%s, want both added", r.status(wrong), r.status(start))
	}
	if err := r.st.SetHidden(r.ctx, wrongSession, model.Ignored, time.Now()); err != nil {
		t.Fatal(err)
	}
	d.Run(r.ctx)
	m.has[9] = false // the only play there was the wrong one's
	if r.status(start) != model.Pending {
		t.Errorf("the few seconds still count as sent: %s", r.status(start))
	}
	_, real := ep(70, 42*60)
	d.Run(r.ctx)
	if r.status(real) != model.Added || len(m.pushed) != 2 || m.pushed[1] != real {
		t.Errorf("real viewing %s, pushed %v", r.status(real), m.pushed)
	}
	if r.status(start) != model.Skipped {
		t.Errorf("the few seconds: %s, want part of the real viewing", r.status(start))
	}
}

func TestWatchedTimesSpread(t *testing.T) {
	end := t0.Add(2 * time.Hour)
	w := store.Watch{Session: &model.Session{StartedAt: t0, EndedAt: &end},
		Items: []model.Item{{ID: 1}, {ID: 2}}}
	got := WatchedTimes(w)
	if got[1] != t0.Add(time.Hour).UnixMilli() || got[2] != end.UnixMilli() {
		t.Errorf("%v", got)
	}
}

func TestRewatchWithinADayWaits(t *testing.T) {
	r := newRig(t)
	first := r.tvSession(7, 100, 95, false)
	// The same film again, starting two hours after the first ended.
	s, _ := r.st.StartSession(r.ctx, r.box, model.App{ID: "com.netflix.ninja"}, "", t0.Add(95*time.Minute+2*time.Hour))
	r.st.Touch(r.ctx, s.ID, s.StartedAt.Add(95*time.Minute), 95*time.Minute, true)
	r.st.CloseSession(r.ctx, s.ID, 0, 0)
	r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "m", TMDB: 7}, RuntimeMinutes: 100}}, []string{"trakt"}, t0)
	its, _ := r.st.Items(r.ctx, s.ID)
	second := its[0].ID
	// another title in between is unaffected
	other := r.tvSession(8, 100, 95, false)

	m := &memSink{has: map[int]bool{}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}, Now: func() time.Time { return t0.Add(10 * time.Hour) }}
	// The first viewing reaches Trakt before the second is looked at.
	r.st.SetDelivery(r.ctx, first, "trakt", model.Added, "", t0)
	d.Run(r.ctx)
	if r.status(first) != model.Added || r.status(other) != model.Added || r.status(second) != model.Pending {
		t.Errorf("first=%s second=%s other=%s", r.status(first), r.status(second), r.status(other))
	}
	del, _ := r.st.DeliveryOf(r.ctx, second, "trakt")
	if del.Error == "" {
		t.Error("no note saying why the second viewing waits")
	}
}

// A one-minute start that was never sent, then the real viewing: one
// viewing in two sessions, so the second is sent.
func TestUnsentStartDoesNotHoldTheViewing(t *testing.T) {
	r := newRig(t)
	start := r.tvSession(7, 100, 1, false) // 1 minute: never eligible
	s, _ := r.st.StartSession(r.ctx, r.box, model.App{ID: "com.netflix.ninja"}, "", t0.Add(20*time.Minute))
	r.st.Touch(r.ctx, s.ID, s.StartedAt.Add(95*time.Minute), 95*time.Minute, true)
	r.st.CloseSession(r.ctx, s.ID, 0, 0)
	r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "m", TMDB: 7}, RuntimeMinutes: 100}}, []string{"trakt"}, t0)
	its, _ := r.st.Items(r.ctx, s.ID)
	m := &memSink{has: map[int]bool{}}
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	// The minute is part of that viewing: marked, never sent on its own.
	if r.status(its[0].ID) != model.Added || r.status(start) != model.Skipped {
		t.Errorf("viewing=%s start=%s", r.status(its[0].ID), r.status(start))
	}
}

// An episode picked up over three sessions (30, 60, then 95 % reached):
// sent once, with the last session; the earlier parts are marked, not sent.
func TestPickedUpOverSessionsIsOneViewing(t *testing.T) {
	r := newRig(t)
	part := func(startMin, posSec int) int64 {
		s, _ := r.st.StartSession(r.ctx, r.box, model.App{ID: "com.netflix.ninja"}, "", t0.Add(time.Duration(startMin)*time.Minute))
		r.st.Touch(r.ctx, s.ID, s.StartedAt.Add(10*time.Minute), 10*time.Minute, true)
		r.st.SetPosition(r.ctx, s.ID, time.Duration(posSec)*time.Second)
		r.st.CloseSession(r.ctx, s.ID, 0, 0)
		r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "s", TMDB: 9, Season: 1, Episode: 2}, RuntimeMinutes: 51}}, []string{"trakt"}, t0)
		its, _ := r.st.Items(r.ctx, s.ID)
		return its[0].ID
	}
	a, b, c := part(0, 900), part(30, 1800), part(60, 2919)
	m := &memSink{has: map[int]bool{}}
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	if len(m.pushed) != 1 || m.pushed[0] != c {
		t.Fatalf("pushed %v, want only the last part", m.pushed)
	}
	if r.status(a) != model.Skipped || r.status(b) != model.Skipped {
		t.Errorf("parts a=%s b=%s", r.status(a), r.status(b))
	}
}

// Half a film one evening, the rest a week later: one viewing, sent once,
// the first half absorbed. Where the TV gives no position (LG), the halves'
// played time adds up.
func TestPickedUpAWeekLater(t *testing.T) {
	for _, kind := range []string{"androidtv", "webos"} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t)
			tv, _ := r.st.EnsureDevice(r.ctx, store.LocalUserID, kind, "TV "+kind, "")
			part := func(start time.Time, played, pos time.Duration) int64 {
				s, _ := r.st.StartSession(r.ctx, tv, model.App{ID: "netflix"}, "", start)
				r.st.Touch(r.ctx, s.ID, start.Add(played), played, true)
				if kind == "androidtv" {
					r.st.SetPosition(r.ctx, s.ID, pos)
				}
				r.st.CloseSession(r.ctx, s.ID, 0, 0)
				r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "m", TMDB: 5}, RuntimeMinutes: 100}}, []string{"trakt"}, t0)
				its, _ := r.st.Items(r.ctx, s.ID)
				return its[0].ID
			}
			first := part(t0.Add(-7*24*time.Hour), 45*time.Minute, 45*time.Minute)
			rest := part(t0, 50*time.Minute, 98*time.Minute)
			m := &memSink{has: map[int]bool{}}
			(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
			if len(m.pushed) != 1 || m.pushed[0] != rest {
				t.Fatalf("pushed %v, want only the second half", m.pushed)
			}
			if r.status(first) != model.Skipped {
				t.Errorf("first half %s, want absorbed", r.status(first))
			}
		})
	}
}

func TestUnsendableAlreadyThereShowsSent(t *testing.T) {
	r := newRig(t)
	there := r.tvSession(1, 0, 45, false)    // runtime unknown, but the live scrobble marked it
	notThere := r.tvSession(2, 0, 45, false) // runtime unknown, not there: waits for you
	m := &memSink{has: map[int]bool{1: true}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	d.Run(r.ctx)
	if r.status(there) != model.Added || r.status(notThere) != model.Pending || len(m.pushed) != 0 {
		t.Errorf("there=%s notThere=%s pushed=%v", r.status(there), r.status(notThere), m.pushed)
	}
	checked := m.checked
	d.Run(r.ctx) // not looked up again right away
	if m.checked != checked {
		t.Errorf("looked up again: %d → %d", checked, m.checked)
	}
}

// waitSink asks to wait, at the check or at the send, until open.
type waitSink struct {
	memSink
	open, atPush bool
}

func (w *waitSink) wait(es []sink.Entry) ([]sink.Result, error) {
	var out []sink.Result
	for _, e := range es {
		out = append(out, sink.Result{ItemID: e.Item.ID, Status: model.Failed, Waits: true, Error: "asked to wait until 23:00 (rate limit)"})
	}
	return out, nil
}

func (w *waitSink) Check(ctx context.Context, es []sink.Entry) ([]sink.Result, error) {
	if !w.open && !w.atPush {
		return w.wait(es)
	}
	return w.memSink.Check(ctx, es)
}

func (w *waitSink) Push(ctx context.Context, es []sink.Entry) ([]sink.Result, error) {
	if !w.open {
		return w.wait(es)
	}
	return w.memSink.Push(ctx, es)
}

// Being asked to wait uses up no attempt: it is sent once, when it ends.
func TestAskedToWaitKeepsItsTurn(t *testing.T) {
	for _, atPush := range []bool{false, true} {
		r := newRig(t)
		id := r.tvSession(1, 100, 95, false)
		w := &waitSink{atPush: atPush}
		d := &Deliverer{Store: r.st, Sinks: []sink.Sink{w}}
		for range 8 {
			if _, err := d.Run(r.ctx); err == nil {
				t.Fatal("the wait is not told")
			}
		}
		if del, _ := r.st.DeliveryOf(r.ctx, id, "trakt"); del.Status != model.Pending || del.Attempts != 0 || del.Error == "" {
			t.Fatalf("while waiting: %+v", del)
		}
		w.open = true
		d.Run(r.ctx)
		d.Run(r.ctx)
		if r.status(id) != model.Added || len(w.pushed) != 1 {
			t.Errorf("after: %s, pushed %v", r.status(id), w.pushed)
		}
	}
}

// One given up by an earlier version while asked to wait goes now; one that
// failed five times for another reason does not.
func TestGivenUpWhileWaitingIsSent(t *testing.T) {
	r := newRig(t)
	waited, broken := r.tvSession(1, 100, 95, false), r.tvSession(2, 100, 95, false)
	for range 5 {
		r.st.SetDelivery(r.ctx, waited, "trakt", model.Failed, "asked to wait until 23:00 (rate limit)", t0)
		r.st.SetDelivery(r.ctx, broken, "trakt", model.Failed, "HTTP 400", t0)
	}
	m := &memSink{}
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	if r.status(waited) != model.Added || r.status(broken) != model.Failed || len(m.pushed) != 1 {
		t.Errorf("waited=%s broken=%s pushed=%v", r.status(waited), r.status(broken), m.pushed)
	}
}

// peekSink can tell from your lists alone what you already have there.
type peekSink struct{ memSink }

func (p *peekSink) Peek(_ context.Context, es []sink.Entry) (map[int64]bool, error) {
	have := map[int64]bool{}
	for _, e := range es {
		have[e.Item.ID] = p.has[e.Item.TMDB]
	}
	return have, nil
}

// What waits is looked up once, not after every start.
func TestWaitingTitlesAreLookedUpOnce(t *testing.T) {
	r := newRig(t)
	id := r.tvSession(1, 100, 50, false)
	m := &peekSink{}
	for range 3 { // three starts
		(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	}
	if m.checked != 1 {
		t.Errorf("asked %d times, want 1", m.checked)
	}
	m.has = map[int]bool{1: true} // marked there by you since
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	if m.checked != 1 || r.status(id) != model.Added {
		t.Errorf("asked %d times, %s", m.checked, r.status(id))
	}
}
