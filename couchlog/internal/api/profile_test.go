package api

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

// A Netflix session that ended well before the activity was read and is
// still unknown is not in your profile; one that ended just before the read,
// barely played, is identified, hidden or old is not flagged.
func TestNotInProfile(t *testing.T) {
	now := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	read := now.Add(-time.Minute)
	a := &API{Now: func() time.Time { return now }, ProfileRead: func(app string) (string, time.Time) {
		if app == "com.netflix.ninja" {
			return "Netflix", read
		}
		return "", time.Time{}
	}}
	sess := func(endedAgo, played time.Duration) *model.Session {
		end := now.Add(-endedAgo)
		return &model.Session{ID: 1, App: model.App{ID: "com.netflix.ninja"}, EndedAt: &end, LastPlayAt: end, Played: played}
	}
	cases := []struct {
		name string
		s    *model.Session
		want bool
	}{
		{"ended an hour before the read", sess(time.Hour, 40*time.Minute), true},
		{"ended just before the read", sess(5*time.Minute, 40*time.Minute), false},
		{"a peek", sess(time.Hour, 2*time.Minute), false},
		{"older than a week", sess(8*24*time.Hour, time.Hour), false},
	}
	for _, c := range cases {
		if got := a.notInProfile(c.s); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	h := sess(time.Hour, time.Hour)
	h.Hidden = model.Ignored
	o := sess(time.Hour, time.Hour)
	o.Open = true
	p := sess(time.Hour, time.Hour)
	p.App.ID = "com.amazon.amazonvideo.livingroom" // no profile read for it
	for _, s := range []*model.Session{h, o, p} {
		if a.notInProfile(s) {
			t.Errorf("flagged %+v", s)
		}
	}
}
