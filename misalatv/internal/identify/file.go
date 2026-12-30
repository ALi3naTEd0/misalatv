package identify

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/release"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// File identifies a video file by its name, cleaned (release.Parse), and how
// long it is. Names are compared in every language TMDB lists; the length
// confirms a film whose name does not say its year, and tells namesakes
// apart. nil when nothing is it for sure: a home video, or one to ask about.
func (id *Identifier) File(ctx context.Context, userID int64, appID string, n release.Name, length time.Duration) (*model.Item, error) {
	if n.Title == "" {
		return nil, nil
	}
	ctx = WithHint(ctx, strings.Join(n.Tries, " "))
	if id.Aliases != nil {
		// what you said it was, by the name it is shown with
		for _, t := range []string{n.Hint(), n.Title} {
			a, err := id.Aliases.FindAlias(ctx, userID, appID, t, 0)
			if err != nil {
				return nil, err
			}
			if a == nil || a.TMDB == 0 {
				continue
			}
			if a.Kind == model.KindMovie && n.Episode == 0 {
				it, err := id.Item(ctx, Movie, a.TMDB, 0, 0)
				return found(it, err)
			}
			if a.Kind != model.KindMovie && n.Episode > 0 {
				s, ep, err := id.fileEpisode(ctx, a.TMDB, n)
				if err != nil || ep == nil {
					return nil, err
				}
				it, err := id.Item(ctx, Show, a.TMDB, s, ep.Number)
				return found(it, err)
			}
		}
	}
	if n.Episode > 0 {
		return id.fileShow(ctx, n, length)
	}
	return id.fileMovie(ctx, n, length)
}

func found(it model.Item, err error) (*model.Item, error) {
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// squash is a name with no spaces either: a file's "Theyre Here" is
// "They're Here", "Wall E" is "WALL·E", and an "&" is often lost.
func squash(s string) string {
	w := strings.Fields(store.NormalizeTitle(s))
	if len(w) > 2 {
		w = slices.DeleteFunc(w, func(x string) bool { return x == "and" })
	}
	return strings.Join(w, "")
}

// rePossessive is whose it is, before a title: files drop it ("Marvel's The
// Punisher", "Guy Ritchie's The Covenant").
var rePossessive = regexp.MustCompile(`^(?:\pL[\pL.]*\s+){0,2}\pL[\pL.]*['’]s\s+`)

func (t Title) squashed(want string) bool {
	return slices.ContainsFunc(t.names(), func(n string) bool {
		return squash(n) == want || squash(rePossessive.ReplaceAllString(n, "")) == want
	})
}

// called are the titles of a kind that go by name in some language, and
// everything of that kind the search gave.
func (id *Identifier) called(ctx context.Context, name string, k Kind) (hits, all []Title, err error) {
	got, err := id.Catalog.Search(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	want := squash(name)
	if want == "" {
		return nil, nil, nil
	}
	for _, t := range got {
		if t.Kind == k {
			all = append(all, t)
			if t.squashed(want) {
				hits = append(hits, t)
			}
		}
	}
	ac, ok := id.Catalog.(AltTitleCatalog)
	if len(hits) > 0 || !ok {
		return hits, all, nil
	}
	for i := range all[:min(len(all), 5)] {
		alt, err := ac.AltTitles(ctx, k, all[i].TMDB)
		if err != nil {
			continue
		}
		all[i].AltNames = addNames(all[i].AltNames, alt...)
		if all[i].squashed(want) {
			hits = append(hits, all[i])
		}
	}
	return hits, all, nil
}

// YearCatalog finds the titles of one kind that came out in a year,
// anywhere: a short name ("Bird") is lost among better known ones without
// it, and a festival's year is not the premiere's. *TMDB is one.
type YearCatalog interface {
	SearchYear(ctx context.Context, k Kind, q string, year int) ([]Title, error)
}

// dated are the titles of a kind that go by name and came out in a year, or
// one year off, and everything the search gave of that year. known are the
// hits a search without the year gives too: the ones people know.
func (id *Identifier) dated(ctx context.Context, name string, k Kind, year int) (hits, all []Title, known map[int]bool, err error) {
	add := func(to *[]Title, ts ...Title) {
		for _, t := range ts {
			if !slices.ContainsFunc(*to, func(o Title) bool { return o.TMDB == t.TMDB }) {
				*to = append(*to, t)
			}
		}
	}
	if yc, ok := id.Catalog.(YearCatalog); ok {
		got, err := yc.SearchYear(ctx, k, name, year)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, t := range got {
			if t.Year < year-3 || t.Year > year+3 {
				continue // a rerelease: a file's year is the film's
			}
			add(&all, t)
			if t.squashed(squash(name)) {
				add(&hits, t)
			}
		}
	}
	byName, found, err := id.called(ctx, name, k)
	if err != nil {
		return nil, nil, nil, err
	}
	known = map[int]bool{}
	near := func(t Title) bool { return t.Year >= year-1 && t.Year <= year+1 }
	for _, t := range byName {
		known[t.TMDB] = true
		if near(t) {
			add(&hits, t)
		}
	}
	for _, t := range found {
		if near(t) {
			add(&all, t)
		}
	}
	return hits, all, known, nil
}

// best keeps the titles that pass, or all when none does.
func best(ts []Title, pass func(Title) bool) []Title {
	var out []Title
	for _, t := range ts {
		if pass(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return ts
	}
	return out
}

// sameLength says whether a file can be a film of runtime minutes: within
// 5 % (a PAL copy runs 4 % faster) or three minutes.
func sameLength(length time.Duration, runtime int) bool {
	want := time.Duration(runtime) * time.Minute
	return runtime > 0 && length > 0 && (length-want).Abs() <= max(3*time.Minute, want/20)
}

func (id *Identifier) fileMovie(ctx context.Context, n release.Name, length time.Duration) (*model.Item, error) {
	runtimes := map[int]int{}
	// those as long as the file; at most ten are looked at
	fits := func(ts []Title) (out []Title, err error) {
		for _, t := range ts[:min(len(ts), 10)] {
			if _, ok := runtimes[t.TMDB]; !ok {
				full, err := id.Catalog.Get(ctx, Movie, t.TMDB)
				if err != nil && !errors.Is(err, ErrNotFound) {
					return nil, err
				}
				runtimes[t.TMDB] = full.Runtime
			}
			if sameLength(length, runtimes[t.TMDB]) {
				out = append(out, t)
			}
		}
		return out, nil
	}
	item := func(t Title) (*model.Item, error) { return found(id.Item(ctx, Movie, t.TMDB, 0, 0)) }
	var near []Title // of its year, by other names than the file's
	for _, name := range n.Tries {
		// the name with its year inside ("Wonder Woman 1984") says no year
		if n.Year == 0 || strings.HasSuffix(name, " "+strconv.Itoa(n.Year)) {
			hits, _, err := id.called(ctx, name, Movie)
			if err != nil {
				return nil, err
			}
			same, err := fits(hits)
			if err != nil {
				return nil, err
			}
			if len(same) == 1 {
				return item(same[0])
			}
			continue
		}
		hits, all, known, err := id.dated(ctx, name, Movie, n.Year)
		if err != nil {
			return nil, err
		}
		near = append(near, all...)
		if len(hits) == 0 {
			continue
		}
		// Namesakes of about that year: the length decides, then whose own
		// title it is (not a translation of it), the closest length, the
		// exact year, and the one a plain search gives.
		own := func(t Title) bool {
			return squash(t.Title) == squash(name) || squash(t.OriginalTitle) == squash(name)
		}
		narrow := func(ts []Title) []Title {
			ts = best(ts, own)
			ts = best(ts, func(t Title) bool {
				return (length - time.Duration(runtimes[t.TMDB])*time.Minute).Abs() <= 90*time.Second
			})
			ts = best(ts, func(t Title) bool { return t.Year == n.Year })
			return best(ts, func(t Title) bool { return known[t.TMDB] })
		}
		same, err := fits(hits)
		if err != nil {
			return nil, err
		}
		if same = narrow(same); len(same) == 1 {
			return item(same[0])
		} else if len(same) > 1 {
			return nil, nil
		}
		if !n.Release {
			return nil, nil // "Boda 2024" may be yours: only its length would say
		}
		// None is that long: another cut, or a length TMDB has wrong or
		// lacks. A sample, a trailer, a short film or a translation's
		// namesake is not it.
		hits = slices.DeleteFunc(hits, func(t Title) bool {
			short, long := 0.6, 2.0
			if !own(t) {
				short, long = 0.8, 1.25
			}
			r := float64(runtimes[t.TMDB])
			return r > 0 && length > 0 && (length.Minutes() < r*short || length.Minutes() > r*long)
		})
		hits = best(hits, func(t Title) bool { return runtimes[t.TMDB] > 0 })
		hits = narrow(best(hits, func(t Title) bool {
			r := float64(runtimes[t.TMDB])
			return length.Minutes() > r*0.88 && length.Minutes() < r*1.12
		}))
		if len(hits) != 1 {
			return nil, nil
		}
		return item(hits[0])
	}
	// Nobody lists that name, but one film the search gave for it is of the
	// same year and just as long: a typo, or a translation TMDB lacks.
	if !n.Release {
		return nil, nil
	}
	var once []Title
	for _, t := range near {
		if !slices.ContainsFunc(once, func(o Title) bool { return o.TMDB == t.TMDB }) {
			once = append(once, t)
		}
	}
	same, err := fits(once)
	if err != nil || len(same) != 1 {
		return nil, err
	}
	return item(same[0])
}

func (id *Identifier) fileShow(ctx context.Context, n release.Name, length time.Duration) (*model.Item, error) {
	for _, name := range n.Tries {
		var hits []Title
		var err error
		if n.Year > 0 {
			hits, _, _, err = id.dated(ctx, name, Show, n.Year)
		}
		if err == nil && len(hits) == 0 {
			hits, _, err = id.called(ctx, name, Show)
		}
		if err != nil {
			return nil, err
		}
		// Of several with that name, the one that has that episode.
		type hit struct {
			show            Title
			season, episode int
			is              Episode
		}
		var have []hit
		for _, t := range hits[:min(len(hits), 6)] {
			s, ep, err := id.fileEpisode(ctx, t.TMDB, n)
			if err != nil {
				return nil, err
			}
			if ep != nil {
				have = append(have, hit{t, s, ep.Number, *ep})
			}
		}
		// Several still ("Vera", "Liar"): the one whose episode is called as
		// the file says, then whose own title it is, then as long as it.
		for _, pass := range []func(hit) bool{
			func(h hit) bool { return n.Called != "" && h.is.Named(store.NormalizeTitle(n.Called)) },
			func(h hit) bool {
				return squash(h.show.Title) == squash(name) || squash(h.show.OriginalTitle) == squash(name)
			},
			func(h hit) bool { return sameLength(length, h.is.Runtime) },
		} {
			var some []hit
			for _, h := range have {
				if pass(h) {
					some = append(some, h)
				}
			}
			if len(some) > 0 {
				have = some
			}
		}
		if len(have) == 1 {
			return found(id.Item(ctx, Show, have[0].show.TMDB, have[0].season, have[0].episode))
		}
		if len(have) > 1 {
			return nil, nil // "The Office" S01E01: ask
		}
	}
	return nil, nil
}

// fileEpisode is where a file's episode is in a show; nil when the show has
// none by that number. One with no season counts through all of them, as
// anime is numbered.
func (id *Identifier) fileEpisode(ctx context.Context, show int, n release.Name) (int, *Episode, error) {
	season, episode := n.Season, n.Episode
	if season == 0 && !n.Special {
		t, err := id.Catalog.Get(ctx, Show, show)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return 0, nil, err
		}
		season = 1
		for _, s := range t.Seasons {
			if s.Number == 0 {
				continue
			}
			season = s.Number
			if episode <= s.Episodes {
				break
			}
			episode -= s.Episodes
		}
	}
	eps, err := id.Catalog.Season(ctx, show, season)
	if errors.Is(err, ErrNotFound) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if i := slices.IndexFunc(eps, func(e Episode) bool { return e.Number == episode }); i >= 0 {
		return season, &eps[i], nil
	}
	return 0, nil, nil
}
