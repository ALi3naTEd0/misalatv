package netflix

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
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

// The furthest point was of the title before (another profile's, at 56 min);
// what plays now began at zero, so it was not picked up anywhere (2026-12-27).
func TestResumeStartNotFromTheTitleBefore(t *testing.T) {
	now := time.Date(2026, 12, 27, 21, 45, 0, 0, time.UTC)
	furthest, live := 56*time.Minute, 10*time.Minute
	s := &model.Session{StartedAt: now.Add(-15 * time.Minute), Played: 14 * time.Minute, Position: &furthest, LivePosition: &live}
	if start, ok := ResumeStart(s, nil, now); ok {
		t.Errorf("taken as picked up at %v", start)
	}
	live = 55 * time.Minute // a small rewind says nothing
	if _, ok := ResumeStart(s, nil, now); !ok {
		t.Error("a title picked up mid-way was lost")
	}
}

func TestUntouched(t *testing.T) {
	since := time.Date(2026, 12, 27, 21, 30, 0, 0, time.UTC)
	film := func(at time.Time) *Video {
		return &Video{ID: 1, Type: "movie", Bookmark: Bookmark{WatchedMS: at.UnixMilli()}}
	}
	if !Untouched(film(since.Add(-9*24*time.Hour)), 1, since) {
		t.Error("last played days ago on this profile")
	}
	if Untouched(film(since.Add(10*time.Minute)), 1, since) {
		t.Error("moved while it played: it is this profile")
	}
	if Untouched(&Video{ID: 1, Type: "movie"}, 1, since) {
		t.Error("no bookmark says nothing")
	}
}
