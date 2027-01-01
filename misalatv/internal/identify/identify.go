// Package identify turns what a session was into exact IDs, using what
// already exists (TMDB for titles and IDs) instead of a catalog of its own.
//
// Three ways in:
//   - Search: the dashboard's picker, by title or by pasting an ID or link.
//   - Auto: right when a device publishes a title (Android TV): an alias the
//     user made wins; otherwise a single exact match by title. Anything less
//     certain is left for the user, because a wrong guess reaches Trakt.
//   - Next: the episode after this one, for the autoplay split.
package identify

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Catalog is where titles come from. *TMDB is the real one.
type Catalog interface {
	Search(ctx context.Context, q string) ([]Title, error)
	Get(ctx context.Context, k Kind, id int) (Title, error)
	Season(ctx context.Context, show, season int) ([]Episode, error)
	Find(ctx context.Context, id, source string) ([]Title, error)
}

// Aliases looks up the user's "this is that" corrections. *store.Store is one.
type Aliases interface {
	FindAlias(ctx context.Context, userID int64, appID, title string, year int) (*model.Alias, error)
}

// DefaultNoGuessApps publish titles that are not film or show titles
// (YouTube video names): only an alias identifies them automatically.
var DefaultNoGuessApps = map[string]bool{
	"com.google.android.youtube.tv": true,
	"com.amazon.firetv.youtube":     true,
	"youtube.leanback.v4":           true,
	"web.youtube":                   true,
}

// Identifier resolves titles to items.
type Identifier struct {
	Catalog     Catalog
	Aliases     Aliases         // nil = no aliases
	NoGuessApps map[string]bool // nil = DefaultNoGuessApps
	// Posters fills posters TMDB lacks (new titles); nil = TMDB only.
	Posters *IMDb
	// History lets Auto continue the show you were watching; nil = off.
	History History
	// Region is your country (ISO 3166-1, "MX"): Auto narrows a title it
	// cannot match exactly to what the app's service carries there.
	Region string
	// EpisodeRuntimes give an episode's length where TMDB has none or only
	// the show's usual one (a show new on a service), asked in order:
	// TheTVDB, then Trakt. Empty: TMDB only.
	EpisodeRuntimes []RuntimeSource
}

// ErrNeedsEpisode means a show was picked without saying which episode.
var ErrNeedsEpisode = errors.New("identify: a show needs a season and an episode")

// Method says how Auto identified a session.
type Method string

const (
	ByAlias        Method = "alias"        // the user said so before
	ByMatch        Method = "match"        // the only exact title match on TMDB (and episode, by number or name)
	ByContinuation Method = "continuation" // the show you were watching in this app, episode confirmed by name
	ByService      Method = "service"      // the only title with those words on the app's service in your country
	ByProgress     Method = "progress"     // the episode is a guess (next after your last one): confirm before sending
	ByNewest       Method = "newest"       // several films with that exact name: the newest, a guess to confirm
)

// Guessed reports whether the item is a guess the user should confirm
// before it is sent anywhere.
func (m Method) Guessed() bool { return m == ByProgress || m == ByNewest }

// Ref is an ID or link pasted into the search box.
type Ref struct {
	Source string // "imdb", "tmdb", "tvdb"
	ID     string
	Kind   Kind // for tmdb refs only
}

var refPatterns = []struct {
	rx     *regexp.Regexp
	source string
}{
	{regexp.MustCompile(`(tt\d{6,10})`), "imdb"},
	{regexp.MustCompile(`themoviedb\.org/(movie|tv)/(\d+)`), "tmdb"},
	{regexp.MustCompile(`(?i)^tmdb[:/ ]?(movie|tv)[:/ ](\d+)$`), "tmdb"},
	{regexp.MustCompile(`(?i)(?:thetvdb\.com/\S*?[?&]id=|^tvdb[:/ ]?)(\d+)`), "tvdb"},
}

// ParseRef recognizes an IMDb id, a TMDB link or "tmdb:movie:123", and a
// TheTVDB link or "tvdb:123".
func ParseRef(q string) (Ref, bool) {
	q = strings.TrimSpace(q)
	for _, p := range refPatterns {
		m := p.rx.FindStringSubmatch(q)
		if m == nil {
			continue
		}
		if p.source == "tmdb" {
			return Ref{Source: "tmdb", Kind: Kind(strings.ToLower(m[1])), ID: m[2]}, true
		}
		return Ref{Source: p.source, ID: m[1]}, true
	}
	return Ref{}, false
}

// Search finds titles for the picker: an ID or link resolves directly,
// anything else searches by title.
func (id *Identifier) Search(ctx context.Context, q string) ([]Title, error) {
	ref, ok := ParseRef(q)
	if !ok {
		return id.Catalog.Search(ctx, q)
	}
	switch ref.Source {
	case "imdb":
		return id.Catalog.Find(ctx, ref.ID, "imdb_id")
	case "tvdb":
		return id.Catalog.Find(ctx, ref.ID, "tvdb_id")
	}
	n, _ := strconv.Atoi(ref.ID)
	t, err := id.Catalog.Get(ctx, ref.Kind, n)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []Title{t}, nil
}

// Item builds the full item for a picked title: IDs, poster, runtime and, for
// a show, the episode's title. A show needs season and episode.
func (id *Identifier) Item(ctx context.Context, k Kind, tmdbID, season, episode int) (model.Item, error) {
	if k == Show && (season < 0 || episode <= 0) {
		return model.Item{}, ErrNeedsEpisode
	}
	t, err := id.Catalog.Get(ctx, k, tmdbID)
	if err != nil {
		return model.Item{}, err
	}
	it := model.Item{
		Identity: model.Identity{Kind: model.KindMovie, Title: t.Title, Year: t.Year,
			TMDB: t.TMDB, TVDB: t.TVDB, IMDb: t.IMDb},
		Poster:         t.Poster,
		RuntimeMinutes: t.Runtime,
	}
	if it.Poster == "" && id.Posters != nil {
		kind := model.KindMovie
		if k == Show {
			kind = model.KindEpisode
		}
		it.Poster = id.Posters.Poster(ctx, kind, t.Title, t.Year, t.IMDb)
	}
	if k == Movie {
		return it, nil
	}
	it.Kind, it.Season, it.Episode = model.KindEpisode, season, episode
	// The episode's own length when TMDB has it; otherwise the show's usual
	// length, marked as estimated (auto-send does not trust an estimate).
	it.RuntimeEstimated = true
	eps, err := id.Catalog.Season(ctx, tmdbID, season)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return model.Item{}, err
	}
	for _, e := range eps {
		if e.Number == episode {
			it.EpisodeTitle = model.EpisodeName(e.Name)
			if e.Runtime > 0 {
				it.RuntimeMinutes, it.RuntimeEstimated = e.Runtime, false
			}
		}
	}
	if it.RuntimeEstimated || it.RuntimeMinutes == 0 || it.EpisodeTitle == "" {
		f, _ := id.otherFacts(ctx, it, it.RuntimeEstimated || it.RuntimeMinutes == 0)
		if f.Runtime > 0 && (it.RuntimeEstimated || it.RuntimeMinutes == 0) {
			it.RuntimeMinutes, it.RuntimeEstimated = f.Runtime, f.Default
		}
		// a source that numbers them otherwise may give a name TMDB has for
		// another episode of the season
		if it.EpisodeTitle == "" && listedAs(eps, store.NormalizeTitle(f.Name)) == 0 {
			it.EpisodeTitle = model.EpisodeName(f.Name)
		}
	}
	if it.RuntimeMinutes == 0 {
		it.RuntimeEstimated = false
	}
	return it, nil
}

// EpisodeFacts is what another source says of an episode: its length in
// minutes and its name, each zero when it has none.
type EpisodeFacts struct {
	Runtime int
	Name    string
	// Default: the length came with a stand-in name ("Episode 3"), so it is
	// the source's usual slot, not the episode's own: an estimate.
	Default bool
}

// RuntimeSource is one place to ask an episode's length and name (TheTVDB,
// Trakt), for episodes TMDB has no length or name for yet.
type RuntimeSource struct {
	// Own: it keeps its own list of episodes. Trakt's is TMDB's.
	Own  bool
	Name string
	Get  func(ctx context.Context, it model.Item) (EpisodeFacts, error)
}

// How long Remembered keeps an answer: a whole one does not change, and one
// that lacks something may be filled in soon.
const (
	keepFacts   = 24 * time.Hour
	keepPartial = time.Hour
)

// Remembered is src with its answers kept for a while: the dashboard asks for
// the same episodes each time it opens. Failures are asked again.
func Remembered(src RuntimeSource) RuntimeSource {
	type key struct{ tmdb, tvdb, season, episode int }
	type answer struct {
		facts EpisodeFacts
		until time.Time
	}
	var mu sync.Mutex
	kept := map[key]answer{}
	get := src.Get
	src.Get = func(ctx context.Context, it model.Item) (EpisodeFacts, error) {
		k := key{it.TMDB, it.TVDB, it.Season, it.Episode}
		mu.Lock()
		got, ok := kept[k]
		mu.Unlock()
		if ok && time.Now().Before(got.until) {
			return got.facts, nil
		}
		f, err := get(ctx, it)
		if err != nil {
			return f, err
		}
		keep := keepFacts
		if f.Runtime == 0 || standIn(f.Name) {
			keep = keepPartial
		}
		now := time.Now()
		mu.Lock()
		if len(kept) >= 2000 {
			maps.DeleteFunc(kept, func(_ key, a answer) bool { return now.After(a.until) })
		}
		kept[k] = answer{f, now.Add(keep)}
		mu.Unlock()
		return f, nil
	}
	return src
}

// otherRuntime asks each of EpisodeRuntimes in turn, briefly: a failure
// there leaves the item as TMDB has it.
func (id *Identifier) otherRuntime(ctx context.Context, it model.Item) int {
	f, _ := id.otherFacts(ctx, it, true)
	return f.Runtime
}

// otherFacts asks each source in turn until one has the length (when
// needRuntime) or else a name; the first name found is kept either way.
func (id *Identifier) otherFacts(ctx context.Context, it model.Item, needRuntime bool) (EpisodeFacts, string) {
	var out EpisodeFacts
	from := ""
	for _, src := range id.EpisodeRuntimes {
		c, cancel := context.WithTimeout(ctx, 8*time.Second)
		f, err := src.Get(c, it)
		cancel()
		if err != nil {
			continue
		}
		if out.Name == "" || (placeholderName(out.Name) && !placeholderName(f.Name) && f.Name != "") {
			out.Name = f.Name
		}
		// a length that comes with a stand-in name is a default: kept only
		// until a source with the episode's own length answers
		if f.Runtime > 0 && (out.Runtime == 0 || (out.Default && !placeholderName(f.Name))) {
			out.Runtime, out.Default, from = f.Runtime, placeholderName(f.Name), src.Name
		}
		if (out.Runtime > 0 && !out.Default) || (!needRuntime && out.Name != "" && !placeholderName(out.Name)) {
			break
		}
	}
	return out, from
}

// FillRuntime is an episode's length and name from EpisodeRuntimes, and
// where the length came from, for an item identified before any source had it.
func (id *Identifier) FillRuntime(ctx context.Context, it model.Item) (EpisodeFacts, string) {
	if it.Kind != model.KindEpisode || it.TMDB == 0 || it.Season <= 0 || it.Episode <= 0 {
		return EpisodeFacts{}, ""
	}
	f, from := id.otherFacts(ctx, it, it.RuntimeMinutes == 0 || it.RuntimeEstimated)
	if f.Name != "" {
		if eps, err := id.Catalog.Season(ctx, it.TMDB, it.Season); err == nil {
			if n := listedAs(eps, store.NormalizeTitle(f.Name)); n > 0 && n != it.Episode {
				f.Name = "" // TMDB has that name for another episode
			}
		}
	}
	return f, from
}

// listedElsewhere: another source (TheTVDB, Trakt) has this episode with a
// length and a real name, so it exists though TMDB does not list it yet. A
// stand-in ("Episode 8", "TBA") with a default length says nothing: Trakt
// lists those ahead of time.
func (id *Identifier) listedElsewhere(ctx context.Context, cur model.Item, season, episode int) bool {
	probe := cur
	probe.Season, probe.Episode = season, episode
	for _, src := range id.EpisodeRuntimes {
		c, cancel := context.WithTimeout(ctx, 8*time.Second)
		f, err := src.Get(c, probe)
		cancel()
		if err == nil && f.Runtime > 0 && !standIn(f.Name) {
			return true
		}
	}
	return false
}

var standInName = regexp.MustCompile(`(?i)^\s*(episode|episodio|épisode|folge|ep\.?)\s*#?\d+\s*$|^\s*(tba|tbd|untitled|sin título)\s*$`)

// placeholderName is a stand-in name ("Episode 3", "TBA"), not an empty one.
func placeholderName(name string) bool {
	return strings.TrimSpace(name) != "" && (standInName.MatchString(name) || isPlaceholder(name))
}

// standIn is a placeholder name, or none.
func standIn(name string) bool {
	return strings.TrimSpace(name) == "" || standInName.MatchString(name)
}

// Next returns the episode after cur: the next number in its season, or the
// first episode of the next season with episodes.
func (id *Identifier) Next(ctx context.Context, cur model.Item) (model.Item, error) {
	if cur.Kind != model.KindEpisode || cur.TMDB == 0 {
		return model.Item{}, fmt.Errorf("identify: next episode needs an identified episode")
	}
	show, err := id.Catalog.Get(ctx, Show, cur.TMDB)
	if err != nil {
		return model.Item{}, err
	}
	s, e := cur.Season, cur.Episode+1
	count := -1
	for _, x := range show.Seasons {
		if x.Number == s {
			count = x.Episodes
		}
	}
	if count >= 0 && e > count && id.listedElsewhere(ctx, cur, s, e) {
		count = e // TMDB lists fewer episodes than there are (a new show): TheTVDB knows this one
	}
	if count >= 0 && e > count {
		s, e = -1, 1
		for _, x := range show.Seasons {
			if x.Number > cur.Season && x.Episodes > 0 {
				s = x.Number
				break
			}
		}
		if s < 0 {
			return model.Item{}, fmt.Errorf("%w: no episode after S%dE%d", ErrNotFound, cur.Season, cur.Episode)
		}
	}
	return id.Item(ctx, Show, cur.TMDB, s, e)
}

// fitBefore and fitAfter bound where an episode ends against its listed
// length: apps move on at the credits (minutes before), and lengths are
// rounded to the minute.
const (
	fitBefore = 4 * time.Minute
	fitAfter  = time.Minute
)

// Fit checks a guessed episode against where it ended (the app moved on to
// the next by itself at ended): the one episode of its season whose length
// fits that point. It returns that episode when it is another one, and
// false when the guess fits, nothing fits, or more than one does (two
// episodes of the same length say nothing).
func (id *Identifier) Fit(ctx context.Context, cur model.Item, ended time.Duration) (model.Item, bool) {
	if cur.Kind != model.KindEpisode || cur.TMDB == 0 || cur.Season <= 0 || ended <= 0 {
		return model.Item{}, false
	}
	eps, err := id.Catalog.Season(ctx, cur.TMDB, cur.Season)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return model.Item{}, false
	}
	lengths := map[int]int{}
	last := 0
	for _, e := range eps {
		lengths[e.Number] = e.Runtime
		last = max(last, e.Number)
	}
	// episodes TMDB does not list yet, when another source has them (a new show)
	for n := last + 1; n <= last+20 && n <= 60; n++ {
		probe := cur
		probe.Season, probe.Episode = cur.Season, n
		f, _ := id.otherFacts(ctx, probe, true)
		if f.Runtime == 0 || standIn(f.Name) {
			break
		}
		lengths[n] = f.Runtime
	}
	fits := []int{}
	for n, m := range lengths {
		if m == 0 {
			probe := cur
			probe.Episode = n
			m = id.otherRuntime(ctx, probe)
		}
		if m == 0 {
			if n == cur.Episode {
				return model.Item{}, false // the guess's own length is unknown: nothing rules it out
			}
			continue
		}
		length := time.Duration(m) * time.Minute
		if ended >= length-fitBefore && ended <= length+fitAfter {
			fits = append(fits, n)
		}
	}
	if len(fits) != 1 || fits[0] == cur.Episode {
		return model.Item{}, false
	}
	it, err := id.Item(ctx, Show, cur.TMDB, cur.Season, fits[0])
	if err != nil {
		return model.Item{}, false
	}
	return it, true
}
