// Package model holds the types every part of MiSalaTV shares: what a device
// reports (Observation), what the engine records (Session, Item) and where
// each item has been sent (Delivery).
package model

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// PlayState is what a device says it is doing.
type PlayState string

const (
	StateOff     PlayState = "off"     // device off or unreachable
	StateIdle    PlayState = "idle"    // on, in a menu or a non-video app
	StatePlaying PlayState = "playing" // a player is playing
	StatePaused  PlayState = "paused"  // a player is paused
)

// App is the foreground app on a device.
type App struct {
	ID   string // device's own id, e.g. "netflix", "com.google.android.youtube.tv"
	Name string // display name, e.g. "Netflix"
}

// Hint is what the device itself says is playing, when it says anything.
// It pre-fills identification; it is never trusted as an identification.
type Hint struct {
	Title    string
	Subtitle string // channel, tagline; YouTube hides real titles here
	Season   int    // 0 if unknown
	Episode  int    // 0 if unknown
	// People are the film's director and lead actors when the page says
	// them (schema.org on Pluto, Tubi): a translated title that TMDB does
	// not know is found by them and its year.
	People []string
}

// Key is the whole hint as one string: a hint that grows (the episode, the
// people arrive after the title) is a new key, worth identifying again.
func (h Hint) Key() string {
	return fmt.Sprintf("%s\x00%s\x00%d\x00%d\x00%s", h.Title, h.Subtitle, h.Season, h.Episode, strings.Join(h.People, "\n"))
}

// Video is the format the device decoded.
type Video struct {
	Codec  string // AV1, HEVC, H.264, VP9, Dolby Vision
	Width  int
	Height int
	HDR    string // SDR, HDR10, HLG, DV

	Audio         string // Dolby Digital+, Dolby Atmos, AAC, DTS; "" when unknown
	AudioChannels int    // 6 = 5.1; 0 when unknown
	AudioKbps     int    // 0 when unknown (streaming apps do not say; a box's is measured)
}

// Identity is an exact identification, from sources that know what played
// (Plex) or from the user picking a title.
type Identity struct {
	Kind         ItemKind
	Title        string // the movie, or the show for episodes
	Year         int
	Season       int
	Episode      int
	EpisodeTitle string
	TMDB         int // of the show for episodes
	TVDB         int
	IMDb         string
}

// Observation is one report from a source: the state of one device at one
// moment. Sources emit them; the engine turns them into sessions.
type Observation struct {
	DeviceID int64
	At       time.Time
	State    PlayState
	App      App
	MediaID  string // device's content id (Android session), "" if none
	Hint     Hint   // zero if the device publishes nothing
	// ContentID is the service's own number for what plays (Tubi), 0 if the
	// app gives none. It can lag behind the title.
	ContentID int64
	Position  *time.Duration // real playback position, nil if unknown
	// PositionUnsure: the position may be far off (its clock not checked
	// yet). It is shown, but not counted as watched.
	PositionUnsure bool
	// HeldAt: no position, because the one published is held at the title's
	// length since MiSalaTV started looking: the place is unknown.
	HeldAt *time.Duration
	// Elapsed: the app plays but gives no place in the title; its sound has
	// been going this long (0: not known how long). The place is then
	// estimated, shown as such and never counted (Tracker.estimate).
	Elapsed *time.Duration
	// AdTime is how much of Elapsed was ads, as far as is known.
	AdTime time.Duration
	// Ad: the app is in an ad break (Prime: "playing" at speed 0 with
	// seeking turned off). Not counted as watched.
	Ad       bool
	Duration *time.Duration // length of what plays, nil if unknown
	Video    *Video         // nil if the device does not report it
	Identity *Identity      // nil unless the source knows exactly what this is
}

// ItemKind is movie or episode.
type ItemKind string

const (
	KindMovie   ItemKind = "movie"
	KindEpisode ItemKind = "episode"
)

// Hidden says why a session is not shown in the main history.
type Hidden string

const (
	Shown   Hidden = ""
	Ignored Hidden = "ignored" // the user hid it
	Short   Hidden = "short"   // under the app's own minimum (YouTube 20 min), kept 7 days
)

// Session is one stretch of playback in one app on one device.
type Session struct {
	ID           int64
	UserID       int64
	DeviceID     int64
	SourceKey    string // unique per source; dedupes imports
	App          App
	StartedAt    time.Time
	LastSeenAt   time.Time
	LastPlayAt   time.Time
	EndedAt      *time.Time // nil while open
	Played       time.Duration
	Open         bool
	Hidden       Hidden
	MediaID      string
	Hint         Hint
	Position     *time.Duration // furthest real position reached
	LivePosition *time.Duration // last sample, for "now playing"
	Video        *Video
	HDRTime      map[string]time.Duration // time per dynamic range; Video.HDR is the longest
	AutoNextFrom *int64                   // session this one was split from on autoplay
	Length       time.Duration            // the app's own length of what plays, 0 if unknown; not stored
}

// Item is what a session actually was; a session may hold several episodes.
type Item struct {
	ID        int64
	SessionID int64
	Identity
	Poster           string
	RuntimeMinutes   int  // from TMDB, 0 if unknown
	RuntimeEstimated bool // borrowed from another listing
	// Guessed: the episode is a guess (the one after your last), never sent
	// until you confirm it by identifying the session.
	Guessed    bool
	ReplacedAt *time.Time // a correction replaced it; nil for current items
}

// SameTitle reports whether two identities are the same movie or episode,
// by external ID when both have one, so a correction to the same thing does
// not take it out of Trakt and send it again.
func (a Identity) SameTitle(b Identity) bool {
	if a.Kind != b.Kind || a.Season != b.Season || a.Episode != b.Episode {
		return false
	}
	switch {
	case a.TMDB != 0 && b.TMDB != 0:
		return a.TMDB == b.TMDB
	case a.IMDb != "" && b.IMDb != "":
		return a.IMDb == b.IMDb
	case a.TVDB != 0 && b.TVDB != 0:
		return a.TVDB == b.TVDB
	}
	return a.Title == b.Title && a.Year == b.Year
}

// Alias says that what a device (or Plex) calls MatchTitle is Identity.
// Season and episode in Identity are ignored: an alias names the movie or the
// show, and the episode comes from the device or the picker.
type Alias struct {
	ID         int64
	UserID     int64
	AppID      string // "" = any app
	MatchTitle string // as the device says it; stored normalized
	MatchYear  int    // 0 = any year
	Identity
	Hits      int
	CreatedAt time.Time
}

// DeliveryStatus is where an item stands with one destination.
type DeliveryStatus string

const (
	Pending  DeliveryStatus = "pending"   // not sent yet
	Ready    DeliveryStatus = "ready"     // the title exists there; not in your history yet
	Added    DeliveryStatus = "added"     // in your history there
	NotFound DeliveryStatus = "not_found" // the service does not have this title (yet)
	Skipped  DeliveryStatus = "skipped"   // nothing to do (already marked by other means)
	Failed   DeliveryStatus = "error"     // the last attempt failed; see Error
	Remove   DeliveryStatus = "remove"    // a correction replaced it: take it out of your history there
	Removed  DeliveryStatus = "removed"   // taken out; the replaced item can go once all are
)

// Delivery is one item's status with one destination ("trakt", "simkl").
type Delivery struct {
	ItemID    int64
	Sink      string
	Status    DeliveryStatus
	Error     string
	Attempts  int
	UpdatedAt time.Time
}

var reEpisodeTitleRef = regexp.MustCompile(`(?i)^\s*S\d+\s*[:.\-]?\s*E\d+\s*[:.\-–·|]?\s*`)

// EpisodeName drops the season and episode some listings put before an
// episode's name ("S1:E1 Like a House on Fire"): they are shown apart.
func EpisodeName(name string) string {
	if out := reEpisodeTitleRef.ReplaceAllString(name, ""); out != "" {
		return out
	}
	return name
}

// PlayerMinutes is the item's length as the player that shows it says it,
// in minutes: it knows the cut that plays, while the databases list a
// nominal one (a third of the sessions ran past it). 0 when length cannot be
// this item's: far from the listed one (a trailer, two episodes in one
// file, a live stream), or, with none listed, no whole film's or episode's.
func (it Item) PlayerMinutes(length time.Duration) int {
	low, high := 10*time.Minute, 4*time.Hour
	if it.Kind == KindMovie {
		low, high = 40*time.Minute, 8*time.Hour
	}
	if it.RuntimeMinutes > 0 && !it.RuntimeEstimated {
		listed := time.Duration(it.RuntimeMinutes) * time.Minute
		low, high = listed*6/10, listed*16/10
	}
	if length < low || length > high {
		return 0
	}
	return int(length.Round(time.Minute).Minutes())
}

// PastEnd says whether pos cannot be a place in this title: well past its
// length (lengths are rounded, and cuts differ a little). It then belongs to
// something else that plays in an app that does not say its titles.
func (it Item) PastEnd(pos time.Duration) bool {
	if it.RuntimeMinutes <= 0 || it.RuntimeEstimated {
		return false
	}
	length := time.Duration(it.RuntimeMinutes) * time.Minute
	return pos > length+max(5*time.Minute, length/10)
}
