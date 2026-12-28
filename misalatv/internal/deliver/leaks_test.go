package deliver

import (
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// play is a closed session of a title: started at, played, and how far it got.
func (r *rig) play(id model.Identity, at time.Time, played, pos time.Duration, runtime int) (session, item int64) {
	r.t.Helper()
	s, err := r.st.StartSession(r.ctx, r.box, model.App{ID: "com.app"}, "", at)
	if err != nil {
		r.t.Fatal(err)
	}
	r.st.Touch(r.ctx, s.ID, at.Add(played), played, true)
	r.st.SetPosition(r.ctx, s.ID, pos)
	r.st.CloseSession(r.ctx, s.ID, 0, 0)
	r.st.Identify(r.ctx, s.ID, []model.Item{{Identity: id, RuntimeMinutes: runtime}}, []string{"trakt", "simkl"}, t0)
	its, _ := r.st.Items(r.ctx, s.ID)
	return s.ID, its[0].ID
}

var film = model.Identity{Kind: model.KindMovie, Title: "m", TMDB: 7}

// The live stop marked the viewing; its start of a day before is part of it,
// not something that still waits (When a Witness Recants, 2026-12-17).
func TestStartOfALiveViewingIsPartOfIt(t *testing.T) {
	r := newRig(t)
	_, start := r.play(film, t0.Add(-26*time.Hour), time.Minute, 4*time.Minute, 112)
	_, whole := r.play(film, t0, 112*time.Minute, 112*time.Minute, 112)
	r.st.MarkWatchedLive(r.ctx, whole, "trakt", t0)
	m := &memSink{has: map[int]bool{}}
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	if r.status(start) != model.Skipped || len(m.pushed) != 0 {
		t.Errorf("start=%s pushed=%v", r.status(start), m.pushed)
	}
}

// A start of seconds that Simkl's peek marked as there does not hold the
// real viewing back from Trakt (The Boy on the Milk Carton, 2026-12-14).
func TestMarkedStartDoesNotHoldTheViewing(t *testing.T) {
	r := newRig(t)
	_, start := r.play(film, t0.Add(-time.Hour), time.Second, time.Second, 85)
	_, whole := r.play(film, t0, 71*time.Minute, 90*time.Minute, 90)
	r.st.SetDelivery(r.ctx, start, "simkl", model.Added, "", t0)
	m := &memSink{has: map[int]bool{}}
	(&Deliverer{Store: r.st, Sinks: []sink.Sink{m}}).Run(r.ctx)
	if r.status(whole) != model.Added || len(m.pushed) != 1 {
		t.Errorf("viewing=%s pushed=%v", r.status(whole), m.pushed)
	}
}

// Played whole while the app's position stood still: sent when the app went
// on to the next episode by itself, otherwise it says so and waits for you.
func TestPositionThatStoodStill(t *testing.T) {
	ep := func(n int) model.Identity {
		return model.Identity{Kind: model.KindEpisode, Title: "s", TMDB: 9, Season: 1, Episode: n}
	}
	r := newRig(t)
	_, stuck := r.play(ep(1), t0.Add(-3*time.Hour), 46*time.Minute, 6*time.Minute, 43)
	_, half := r.play(ep(5), t0.Add(-2*time.Hour), 20*time.Minute, 20*time.Minute, 43)
	m := &memSink{has: map[int]bool{}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	d.Run(r.ctx)
	del, _ := r.st.DeliveryOf(r.ctx, stuck, "trakt")
	if del.Status != model.Pending || !strings.HasPrefix(del.Error, "Played 46 of 43 min") {
		t.Errorf("stuck: %s %q", del.Status, del.Error)
	}
	del, _ = r.st.DeliveryOf(r.ctx, half, "trakt")
	if !strings.HasPrefix(del.Error, "Watched 46%") {
		t.Errorf("half: %q", del.Error)
	}
	pos := 18 * time.Minute
	w := store.Watch{Session: &model.Session{Played: 33 * time.Minute, Position: &pos}, DeviceKind: "androidtv",
		Items: []model.Item{{Identity: ep(2), RuntimeMinutes: 33}}, FollowedByNext: true}
	if ok, note := (&Deliverer{}).Eligible(w); !ok {
		t.Errorf("went on to the next one: %q", note)
	}
	w.Session.Played = 20 * time.Minute
	if ok, _ := (&Deliverer{}).Eligible(w); ok {
		t.Error("another title picked halfway counts as watched")
	}
}

// Three minutes played and a place seven minutes past the episode's end: that
// was another title on Netflix, which does not say what plays (2026-12-27).
func TestPlacePastTheEndIsNotWatched(t *testing.T) {
	w := func(played, pos time.Duration) store.Watch {
		return store.Watch{Session: &model.Session{Played: played, Position: &pos}, DeviceKind: "androidtv",
			Items: []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "s", TMDB: 1, Season: 1, Episode: 2}, RuntimeMinutes: 44}}}
	}
	d := &Deliverer{}
	if ok, why := d.Eligible(w(3*time.Minute, 51*time.Minute+35*time.Second)); ok || !strings.Contains(why, "something else") {
		t.Errorf("sent (%q)", why)
	}
	if ok, why := d.Eligible(w(50*time.Minute, 51*time.Minute)); !ok {
		t.Errorf("a longer cut watched whole was not sent: %s", why)
	}
	if ok, why := d.Eligible(w(20*time.Minute, 43*time.Minute)); !ok {
		t.Errorf("picked up and finished was not sent: %s", why)
	}
}

// oneMark is a destination like Simkl: one mark per title.
type oneMark struct{ memSink }

func (*oneMark) OneMark() bool { return true }

// A wrong viewing hidden does not take away the mark of the real one of days
// before (Beyond Society, 2026-12-27); with no other viewing, it goes.
func TestHiddenViewingKeepsTheMarkOfARealOne(t *testing.T) {
	r := newRig(t)
	m := &oneMark{memSink{has: map[int]bool{}}}
	d := &Deliverer{Store: r.st, Sinks: []sink.Sink{m}}
	r.play(film, t0.Add(-9*24*time.Hour), 90*time.Minute, 90*time.Minute, 90)
	if _, err := d.Run(r.ctx); err != nil || len(m.pushed) != 1 {
		t.Fatalf("pushed %v, err %v", m.pushed, err)
	}
	wrong, wrongItem := r.play(film, t0, 20*time.Minute, 20*time.Minute, 90)
	r.st.SetHidden(r.ctx, wrong, model.Ignored, t0)
	d.Run(r.ctx)
	if len(m.removed) != 0 || r.status(wrongItem) != model.Removed {
		t.Errorf("removed %v, status %s", m.removed, r.status(wrongItem))
	}

	alone := model.Identity{Kind: model.KindMovie, Title: "n", TMDB: 8}
	s, it := r.play(alone, t0.Add(-5*time.Hour), 90*time.Minute, 90*time.Minute, 90)
	d.Run(r.ctx)
	r.st.SetHidden(r.ctx, s, model.Ignored, t0)
	d.Run(r.ctx)
	if len(m.removed) != 1 || m.removed[0] != it {
		t.Errorf("removed %v, want %d", m.removed, it)
	}
}
