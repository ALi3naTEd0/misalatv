package netflix

import (
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// BookmarkSlack is how far a bookmark may be from the TV's position (beyond
// the time between the two readings) and still be the same playback.
const BookmarkSlack = 2 * time.Minute

// Untouched says whether this profile has not played the movie or episode id
// of v since a moment: its bookmark, which Netflix moves within seconds of
// playing, is older. Something at the same minute then plays on another profile.
func Untouched(v *Video, id int64, since time.Time) bool {
	old := func(b Bookmark) bool { return b.WatchedMS > 0 && b.Watched().Before(since.Add(-time.Minute)) }
	if v == nil {
		return false
	}
	if v.Type == "movie" {
		return old(v.Bookmark)
	}
	for _, se := range v.Seasons {
		for _, e := range se.Episodes {
			if e.ID == id {
				return old(e.Bookmark)
			}
		}
	}
	return false
}

// AtBookmark finds the movie or episode of v that session s was playing: its
// bookmark was moved during s (or within a few minutes after its last play)
// and sits where the TV's position was then. Only one may fit; two (an
// episode and the next, both near the same point) is no answer.
func AtBookmark(v *Video, s *model.Session, now time.Time) (Viewed, bool) {
	pos := s.LivePosition
	if pos == nil {
		pos = s.Position
	}
	if v == nil || pos == nil {
		return Viewed{}, false
	}
	ref := s.LastPlayAt
	if s.Open {
		ref = now
	}
	fits := func(b Bookmark) bool {
		if b.WatchedMS == 0 {
			return false
		}
		w := b.Watched()
		if w.Before(s.StartedAt.Add(-time.Minute)) || w.After(ref.Add(3*time.Minute)) {
			return false
		}
		gap := ref.Sub(w)
		if gap < 0 {
			gap = -gap
		}
		d := time.Duration(b.Offset)*time.Second - *pos
		if d < 0 {
			d = -d
		}
		if d > BookmarkSlack+gap {
			return false
		}
		if w.Before(s.StartedAt.Add(30 * time.Second)) {
			// From when s began: it is s's only where s began. One left at
			// 11 min seconds before a new title is not that title.
			began := time.Duration(b.Offset)*time.Second - max(*pos-s.Played, 0)
			return began.Abs() <= BookmarkSlack
		}
		return true
	}
	var found []Viewed
	if v.Type == "movie" && fits(v.Bookmark) {
		found = append(found, Viewed{MovieID: v.ID, Title: v.Title})
	}
	for _, se := range v.Seasons {
		for _, e := range se.Episodes {
			if fits(e.Bookmark) {
				found = append(found, Viewed{MovieID: e.ID, Series: v.ID, Title: v.Title, SeriesTitle: v.Title, EpisodeTitle: e.Title})
			}
		}
	}
	if len(found) != 1 {
		return Viewed{}, false
	}
	return found[0], true
}
