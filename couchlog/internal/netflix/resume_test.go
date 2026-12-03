package netflix

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

func TestResumed(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 10, 0, 0, time.UTC)
	dur := func(m int) *time.Duration { d := time.Duration(m) * time.Minute; return &d }
	// Yesterday's film stopped at 51 min; tonight it starts at 52 (71 reached after 19 played).
	prev := &model.Session{StartedAt: now.Add(-9 * time.Hour), Position: dur(51)}
	sess := &model.Session{StartedAt: now.Add(-20 * time.Minute), Played: 19 * time.Minute, Position: dur(71)}
	old := []Viewed{{DateMS: now.Add(-9 * time.Hour).UnixMilli()}}
	if !Resumed(sess, prev, old, now) {
		t.Error("picked up where it stopped, hours later: not resumed")
	}
	if Resumed(sess, prev, []Viewed{{DateMS: now.Add(-19 * time.Minute).UnixMilli()}}, now) {
		t.Error("Netflix listed a new title around its start")
	}
	fresh := &model.Session{StartedAt: sess.StartedAt, Played: 19 * time.Minute, Position: dur(20)}
	if Resumed(fresh, prev, old, now) {
		t.Error("started from the beginning")
	}
	elsewhere := &model.Session{StartedAt: sess.StartedAt, Played: 19 * time.Minute, Position: dur(40)}
	if Resumed(elsewhere, prev, old, now) {
		t.Error("starts far from where the last one stopped")
	}
	if Resumed(sess, prev, old, sess.StartedAt.Add(2*time.Minute)) {
		t.Error("too new: Netflix may still list a new title")
	}
	if Resumed(sess, nil, old, now) {
		t.Error("no previous session")
	}
}
