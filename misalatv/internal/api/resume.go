package api

import (
	"context"
	"math"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

const (
	// watchedShare is the part of a title from which it counts as watched, as
	// for Trakt and Simkl (deliver): what is left is mostly the credits.
	watchedShare = 0.8
	// resumeWindow is how far back the parts of one viewing go.
	resumeWindow = 120 * 24 * time.Hour
)

// unfinished says how far (0-1) you got in the last episode of a session you
// left before its end, over all its parts. False when it was watched, still
// plays, or there is no telling: no length, several episodes in the session,
// or a library (Plex, Jellyfin, Emby) that lists only what was watched.
func (a *API) unfinished(ctx context.Context, p played, kinds map[int64]store.Device) (float64, bool, error) {
	if p.sess.Open || len(p.items) != 1 || p.items[0].RuntimeMinutes <= 0 {
		return 0, false, nil
	}
	switch kinds[p.sess.DeviceID].Kind {
	case "plex", "jellyfin", "emby":
		return 0, false, nil
	}
	it := p.items[0]
	ds, err := a.Store.Deliveries(ctx, it.ID)
	if err != nil {
		return 0, false, err
	}
	for _, d := range ds {
		// skipped: the part of a viewing that is there already
		if d.Status == model.Added || d.Status == model.Skipped {
			return 0, false, nil
		}
	}
	w := store.Watch{Session: p.sess, Items: p.items}
	// opened again just after watching it, for the end or by mistake
	prev, err := a.Store.SeenShortlyBefore(ctx, w, "", 24*time.Hour, watchedShare)
	if err != nil || prev != nil {
		return 0, false, err
	}
	parts, err := a.Store.Parts(ctx, w, resumeWindow)
	if err != nil {
		return 0, false, err
	}
	length := time.Duration(it.RuntimeMinutes) * time.Minute
	// The furthest point says it where there is one; a part played for the
	// whole length was watched whatever its position says. With no position
	// anywhere, the time played adds up.
	var pos, total, longest time.Duration
	add := func(at, played time.Duration) {
		pos, longest = max(pos, at), max(longest, played)
		total += played
	}
	var at time.Duration
	if p.sess.Position != nil {
		at = *p.sess.Position
	}
	add(at, p.sess.Played)
	for _, x := range parts {
		add(x.Position, x.Played)
	}
	if pos == 0 {
		pos = total
	}
	far := float64(pos) / float64(length)
	if far >= watchedShare || float64(longest) >= watchedShare*float64(length) {
		return 0, false, nil
	}
	return math.Round(far*1000) / 1000, true, nil
}
