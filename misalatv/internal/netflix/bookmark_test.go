package netflix

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestAtBookmark(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 41, 28, 0, time.UTC)
	d := func(s int) *time.Duration { x := time.Duration(s) * time.Second; return &x }
	bm := func(ago time.Duration, offset int) Bookmark {
		return Bookmark{WatchedMS: now.Add(-ago).UnixMilli(), Offset: offset}
	}
	// Seen on 2026-12-03: Netflix's bookmark 7 s old at 5023 s, the box at 5030 s.
	movie := &Video{ID: 1, Type: "movie", Title: "Marcos", Bookmark: bm(7*time.Second, 5023)}
	open := &model.Session{Open: true, StartedAt: now.Add(-50 * time.Minute), LivePosition: d(5030)}
	if v, ok := AtBookmark(movie, open, now); !ok || v.MovieID != 1 || v.Series != 0 {
		t.Errorf("playing movie: %+v %v", v, ok)
	}
	// The bookmark was moved before this session began: another viewing.
	if _, ok := AtBookmark(&Video{ID: 1, Type: "movie", Bookmark: bm(3*time.Hour, 5023)}, open, now); ok {
		t.Error("bookmark from before the session")
	}
	// Same time, far from the TV's position: something else.
	if _, ok := AtBookmark(&Video{ID: 1, Type: "movie", Bookmark: bm(7*time.Second, 1200)}, open, now); ok {
		t.Error("bookmark far from the position")
	}

	show := &Video{ID: 9, Type: "show", Title: "Show"}
	show.Seasons = make([]struct {
		Seq      int `json:"seq"`
		Episodes []struct {
			ID       int64    `json:"id"`
			Seq      int      `json:"seq"`
			Title    string   `json:"title"`
			Runtime  int      `json:"runtime"`
			Bookmark Bookmark `json:"bookmark"`
		} `json:"episodes"`
	}, 1)
	show.Seasons[0].Seq = 2
	show.Seasons[0].Episodes = append(show.Seasons[0].Episodes,
		struct {
			ID       int64    `json:"id"`
			Seq      int      `json:"seq"`
			Title    string   `json:"title"`
			Runtime  int      `json:"runtime"`
			Bookmark Bookmark `json:"bookmark"`
		}{ID: 21, Seq: 1, Bookmark: bm(40*24*time.Hour, 2000)},
		struct {
			ID       int64    `json:"id"`
			Seq      int      `json:"seq"`
			Title    string   `json:"title"`
			Runtime  int      `json:"runtime"`
			Bookmark Bookmark `json:"bookmark"`
		}{ID: 22, Seq: 2, Title: "Two", Bookmark: bm(20*time.Minute, 1500)})
	// A closed session: stopped 20 min ago at 1500 s, picked up a month after
	// the episode before.
	closed := &model.Session{StartedAt: now.Add(-time.Hour), LastPlayAt: now.Add(-20 * time.Minute), Position: d(1600), LivePosition: d(1505)}
	if v, ok := AtBookmark(show, closed, now); !ok || v.MovieID != 22 || v.Series != 9 {
		t.Errorf("episode: %+v %v", v, ok)
	}
	if _, ok := AtBookmark(show, &model.Session{StartedAt: now.Add(-time.Hour), LastPlayAt: now}, now); ok {
		t.Error("no position: no answer")
	}
}

// The title before, left seconds earlier, is not the one that plays now.
func TestAtBookmarkOfTheTitleBefore(t *testing.T) {
	start := time.Now().Add(-8 * time.Minute)
	pos := 7 * time.Minute
	s := &model.Session{Open: true, StartedAt: start, LastPlayAt: time.Now(), Position: &pos, Played: pos}
	left := func(offset int) *Video {
		return &Video{ID: 1, Type: "movie", Bookmark: Bookmark{WatchedMS: start.Add(-8 * time.Second).UnixMilli(), Offset: offset}}
	}
	if v, ok := AtBookmark(left(668), s, time.Now()); ok {
		t.Errorf("a new title is the one before: %+v", v)
	}
	at := 668*time.Second + pos // the same one, picked up again where it was
	s.Position = &at
	if _, ok := AtBookmark(left(668), s, time.Now()); !ok {
		t.Error("the same title picked up again is not known")
	}
}
