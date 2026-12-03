package netflix

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

func TestResumeStart(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 10, 0, 0, time.UTC)
	dur := func(m int) *time.Duration { d := time.Duration(m) * time.Minute; return &d }
	// Tonight it reached 71 min after 19 played: it started at 52.
	sess := &model.Session{StartedAt: now.Add(-20 * time.Minute), Played: 19 * time.Minute, Position: dur(71)}
	old := []Viewed{{DateMS: now.Add(-9 * time.Hour).UnixMilli()}}
	if start, ok := ResumeStart(sess, old, now); !ok || start != 52*time.Minute {
		t.Errorf("start %v ok %v, want 52m true", start, ok)
	}
	if _, ok := ResumeStart(sess, []Viewed{{DateMS: now.Add(-19 * time.Minute).UnixMilli()}}, now); ok {
		t.Error("Netflix listed a new title around its start")
	}
	fresh := &model.Session{StartedAt: sess.StartedAt, Played: 19 * time.Minute, Position: dur(20)}
	if _, ok := ResumeStart(fresh, old, now); ok {
		t.Error("started from the beginning")
	}
	if _, ok := ResumeStart(sess, old, sess.StartedAt.Add(2*time.Minute)); ok {
		t.Error("too new: Netflix may still list a new title")
	}
	if _, ok := ResumeStart(&model.Session{StartedAt: sess.StartedAt}, old, now); ok {
		t.Error("no position")
	}
}

// Back to A after B, mid-way: Continuations would take the newest entry (B),
// so a session that starts mid-title is kept away from it.
func TestMidTitleIsNotAContinuation(t *testing.T) {
	d := func(m int) *time.Duration { x := time.Duration(m) * time.Minute; return &x }
	back := &model.Session{Played: 10 * time.Minute, Position: d(40)} // started at 30
	if !MidTitle(back) {
		t.Error("started at 30 min: mid-title")
	}
	if MidTitle(&model.Session{Played: 10 * time.Minute, Position: d(11)}) {
		t.Error("started at 1 min: from the top")
	}
	if MidTitle(&model.Session{Played: 10 * time.Minute}) {
		t.Error("no position: unknown, not mid-title")
	}
}
