// Package sink defines the destinations MiSalaTV sends your history to:
// Trakt and Simkl today. Each lives in its own subpackage.
package sink

import (
	"context"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Entry is one viewing to send: what it was and when it was watched.
type Entry struct {
	Item      model.Item
	WatchedAt int64 // Unix milliseconds
}

// Result is what a destination said about one entry.
type Result struct {
	ItemID int64
	Status model.DeliveryStatus
	Error  string // set when Status is Failed; a reason for people otherwise
	// Waits: Failed only because the service asked to wait, or could not be
	// reached. It said nothing of the entry, which keeps its turn.
	Waits bool
	Page  string // the title's page there, when the answer gave it
}

// Sink is a destination for watch history. Everything goes by external ID
// (TMDB, IMDb, TVDB), never by title.
type Sink interface {
	// Name is the delivery key: "trakt", "simkl".
	Name() string

	// Check reports, without changing anything, whether each entry is
	// already in your history there (Added), exists there but is not in your
	// history (Ready), or is unknown to the service (NotFound). Auto-send
	// calls it first so nothing is ever sent twice.
	Check(ctx context.Context, entries []Entry) ([]Result, error)

	// Push adds the entries to your history. Implementations respect the
	// service's rate limits and Retry-After.
	Push(ctx context.Context, entries []Entry) ([]Result, error)

	// Remove takes entries out of your history: the plays of an item that a
	// correction replaced (status Remove). Only the play at WatchedAt goes,
	// never other viewings of the same title. Success is Removed.
	Remove(ctx context.Context, entries []Entry) ([]Result, error)
}

// OneMarker is a destination that keeps one mark per title or episode, not
// one per viewing: removing a viewing there removes them all.
type OneMarker interface {
	OneMark() bool
}

// Peeker is a destination that can say which entries are already in your
// history from your lists alone, without asking for each title.
type Peeker interface {
	Peek(ctx context.Context, entries []Entry) (have map[int64]bool, err error) // by item id
}

// Finder is a destination that can look up a title's page without using up
// its daily quota, also while it asks to wait. "" = it does not have it.
type Finder interface {
	Find(ctx context.Context, it model.Item) (page string, err error)
}

// Live is a destination that can follow playback as it happens (scrobble):
// your profile there shows what you are watching, and a stop past the
// service's own threshold (80 % on Trakt and Simkl) adds it to your history.
type Live interface {
	Sink
	// Scrobble reports "start", "pause" or "stop" at progress (0–100).
	// Watched says the service added the item to your history (a stop
	// past its threshold, or one it already had from the last hour).
	Scrobble(ctx context.Context, action string, it model.Item, progress float64) (watched bool, err error)
}

// Seer is a destination that can list everything you have watched there,
// with what MiSalaTV recorded before it existed: "movie:<tmdb>" and
// "show:<tmdb>" (any episode seen). Suggestions leave these out.
type Seer interface {
	Seen(ctx context.Context) (map[string]bool, error)
}

// WatchedShow is a show you watched as a destination has it.
type WatchedShow struct {
	TMDB   int
	Title  string
	LastAt time.Time       // when you last watched it, zero if it does not say
	Seen   map[[2]int]bool // {season, episode}, no specials
	// Completed: you finished what was out, for one that says so without
	// listing the episodes (Simkl).
	Completed bool
	Dropped   bool // you left it: nothing of it is news
}

// ShowSeer is a destination that lists the shows you watched, episode by
// episode, with those from before MiSalaTV (read only).
type ShowSeer interface {
	WatchedShows(ctx context.Context) ([]WatchedShow, error)
}

// Rated is a rating of a film or show kept somewhere else, 1–10.
type Rated struct {
	Kind   string // movie | show
	TMDB   int
	Rating int
	Title  string
	Year   int
}

// Rater is a destination that keeps ratings of films and shows.
type Rater interface {
	Name() string
	Ratings(ctx context.Context) ([]Rated, error)
	// Rate sets a rating there; 0 removes it.
	Rate(ctx context.Context, kind string, tmdb, rating int) error
}

// PlaybackForgetter is a destination that keeps where you stopped a title
// ("continue watching") and can drop it: for a session that was not yours.
type PlaybackForgetter interface {
	Sink
	ForgetPlayback(ctx context.Context, it model.Item) error
}

// Wanted is a title on a list of yours somewhere else (to watch).
type Wanted struct {
	Kind  string // movie | show
	TMDB  int
	IMDb  string
	Title string
	Year  int
}

// Lister is a service that keeps a list of titles you want to watch
// (Trakt's watchlist, Simkl's "plan to watch", Plex's watchlist). Read only.
type Lister interface {
	Name() string
	Watchlist(ctx context.Context) ([]Wanted, error)
}
