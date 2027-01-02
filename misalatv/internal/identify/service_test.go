package identify

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// providerCatalog is fakeCatalog plus where each title streams.
type providerCatalog struct {
	*fakeCatalog
	where map[string]map[string][]int // "movie:1" → region → provider ids
}

func (p *providerCatalog) Providers(_ context.Context, k Kind, id int) (map[string][]int, error) {
	return p.where[fmt.Sprintf("%s:%d", k, id)], nil
}

func disney(title string) *model.Session {
	return &model.Session{App: model.App{ID: "com.disney.disneyplus"}, Hint: model.Hint{Title: title}}
}

// Disney+ publishes its own Spanish title; TMDB knows the film by its
// English one. The film on Disney+ in Mexico that shares the name in it is it.
func TestAutoServiceTranslatedTitle(t *testing.T) {
	randall := Title{Kind: Movie, TMDB: 1127399, Title: "The Randall Scandal: Love, Loathing, and Vanderpump", Year: 2023}
	other := Title{Kind: Movie, TMDB: 5, Title: "Randall's Island", Year: 2018}
	obsession := Title{Kind: Show, TMDB: 203505, Title: "Scandal: Story of an Obsession", OriginalTitle: "Escándalo, relato de una obsesión"}
	q := "El escándalo de Randall Emmet"
	fc := &fakeCatalog{
		titles:   map[string]Title{"movie:1127399": randall, "movie:5": other},
		searches: map[string][]Title{q: {randall}, "escándalo": {obsession}, "Randall": {other}},
	}
	pc := &providerCatalog{fakeCatalog: fc, where: map[string]map[string][]int{
		"movie:1127399": {"MX": {337}, "US": {15}},
		"movie:5":       {"US": {337}}, // on Disney+, but not in Mexico
		"tv:203505":     {"MX": {8}},   // in Mexico, but on Netflix
	}}
	id := &Identifier{Catalog: pc, Region: "MX"}
	ctx := context.Background()
	it, how, err := id.Auto(ctx, store.LocalUserID, disney(q))
	if err != nil || it == nil || it.TMDB != 1127399 || it.Kind != model.KindMovie || how != ByService {
		t.Fatalf("want The Randall Scandal by service, got %+v %q %v", it, how, err)
	}

	// Two titles on the service share the name: ask.
	pc.where["movie:5"] = map[string][]int{"MX": {337}}
	fc.searches[q] = []Title{randall, other}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, disney(q)); it != nil {
		t.Fatalf("two candidates on Disney+, still picked %+v", it)
	}

	// A candidate sharing only an everyday word is no match.
	fc.searches["La casa de papel"] = []Title{{Kind: Show, TMDB: 9, Title: "Casa"}}
	pc.where["tv:9"] = map[string][]int{"MX": {337}}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, disney("La casa de papel")); it != nil {
		t.Fatalf("matched on a short common word: %+v", it)
	}
}

func hboAt(title string, pos time.Duration) *model.Session {
	return &model.Session{App: model.App{ID: "com.wbd.stream"}, Hint: model.Hint{Title: title}, Position: &pos}
}

// HBO Max's "Seized" (2026) is too new to have provider data; the 2020
// film is on Prime Video and the 2021 one is a 9-minute short. Past minute
// nine only the new one can be it.
func TestAutoServiceByElimination(t *testing.T) {
	doc := Title{Kind: Movie, TMDB: 1596266, Title: "Seized", Year: 2026, Runtime: 94}
	film := Title{Kind: Movie, TMDB: 572751, Title: "Seized", Year: 2020, Runtime: 85}
	short := Title{Kind: Movie, TMDB: 830146, Title: "Seized", Year: 2021, Runtime: 9}
	border := Title{Kind: Show, TMDB: 227144, Title: "Contraband: Seized at the Border"}
	airport := Title{Kind: Show, TMDB: 274942, Title: "Contraband: Seized at the Airport"}
	fc := &fakeCatalog{
		titles:   map[string]Title{"movie:1596266": doc, "movie:572751": film, "movie:830146": short},
		searches: map[string][]Title{"Seized": {doc, film, short, border, airport}},
	}
	pc := &providerCatalog{fakeCatalog: fc, where: map[string]map[string][]int{
		"movie:572751": {"MX": {119}, "US": {119}},
		"tv:227144":    {"MX": {1899}}, // only share the word, on HBO Max here
		"tv:274942":    {"MX": {1899}},
	}}
	id := &Identifier{Catalog: pc, Region: "MX"}
	ctx := context.Background()

	if it, _, _ := id.Auto(ctx, store.LocalUserID, hboAt("Seized", 5*time.Minute)); it != nil {
		t.Fatalf("at minute 5 the short is still possible, picked %+v", it)
	}
	it, how, err := id.Auto(ctx, store.LocalUserID, hboAt("Seized", 10*time.Minute))
	if err != nil || it == nil || it.TMDB != 1596266 || how != ByService {
		t.Fatalf("want Seized (2026), got %+v %q %v", it, how, err)
	}

	// Behind a VPN: on HBO Max in the US only, named exactly that.
	pc.where["movie:830146"] = map[string][]int{"US": {1899}}
	it, _, _ = id.Auto(ctx, store.LocalUserID, hboAt("Seized", 5*time.Minute))
	if it == nil || it.TMDB != 830146 {
		t.Fatalf("want the one on HBO Max abroad, got %+v", it)
	}

	// The new one gets provider data, on HBO Max outside Mexico only.
	pc.where["movie:830146"] = nil
	pc.where["movie:1596266"] = map[string][]int{"US": {1899}}
	it, _, _ = id.Auto(ctx, store.LocalUserID, hboAt("Seized", time.Minute))
	if it == nil || it.TMDB != 1596266 {
		t.Fatalf("want Seized (2026) on HBO Max abroad, got %+v", it)
	}
}

// A new Disney+ docuseries TMDB lists by its English name only, with no
// services yet: the one show holding the Spanish title's names is it, and
// a film or a show missing one of them is not.
func TestOnServiceUnlistedShow(t *testing.T) {
	overkill := Title{Kind: Show, TMDB: 345210, Title: "Overkill: What Happened to Todd Stermer?", Year: 2026}
	q := "Por la fuerza: ¿Qué le pasó a Todd Stermer?"
	fc := &fakeCatalog{searches: map[string][]Title{"Stermer": {overkill}}}
	pc := &providerCatalog{fakeCatalog: fc, where: map[string]map[string][]int{}}
	id := &Identifier{Catalog: pc, Region: "MX"}
	ctx := context.Background()
	got, err := id.onService(ctx, disney(q), q)
	if err != nil || got == nil || got.TMDB != 345210 {
		t.Fatalf("want Overkill, got %+v %v", got, err)
	}
	// on another service in Mexico: not it
	pc.where["tv:345210"] = map[string][]int{"MX": {8}}
	if got, _ := id.onService(ctx, disney(q), q); got != nil {
		t.Fatalf("on Netflix, still picked %+v", got)
	}
	delete(pc.where, "tv:345210")
	// two such shows: ask
	fc.searches["Stermer"] = []Title{overkill, {Kind: Show, TMDB: 7, Title: "The Stermer Files"}}
	if got, _ := id.onService(ctx, disney(q), q); got != nil {
		t.Fatalf("two shows, still picked %+v", got)
	}
	// a film is never taken on a word alone
	fc.searches["Stermer"] = []Title{{Kind: Movie, TMDB: 8, Title: "Stermer"}}
	if got, _ := id.onService(ctx, disney(q), q); got != nil {
		t.Fatalf("film on a word: %+v", got)
	}
}

// Disney+ calls Terror at the Mall (2014) "Terror in the Mall", which is the
// exact name of a 1998 film it does not have.
func TestAutoServiceNearName(t *testing.T) {
	film := Title{Kind: Movie, TMDB: 121829, Title: "Terror in the Mall", Year: 1998}
	doc := Title{Kind: Movie, TMDB: 293126, Title: "Terror at the Mall", Year: 2014}
	fc := &fakeCatalog{
		titles:   map[string]Title{"movie:121829": film, "movie:293126": doc},
		searches: map[string][]Title{"Terror in the Mall": {film}, "terror mall": {film, doc}},
	}
	pc := &providerCatalog{fakeCatalog: fc, where: map[string]map[string][]int{
		"movie:121829": {"DE": {28}},
		"movie:293126": {"ES": {337}},
	}}
	id := &Identifier{Catalog: pc, Region: "MX"}
	ctx := context.Background()
	want := func(tmdb int, how Method, why string) {
		t.Helper()
		it, got, err := id.Auto(ctx, store.LocalUserID, disney("Terror in the Mall"))
		if err != nil || it == nil || it.TMDB != tmdb || got != how {
			t.Errorf("%s: got %+v %q %v", why, it, got, err)
		}
	}
	want(293126, ByService, "only the near name is on Disney+")

	pc.where["movie:121829"] = map[string][]int{"US": {337}}
	want(121829, ByMatch, "the exact one is on Disney+ too")

	pc.where["movie:121829"] = nil
	want(121829, ByMatch, "nothing known of the exact one")

	pc.where["movie:121829"] = map[string][]int{"DE": {28}}
	pc.where["movie:293126"] = map[string][]int{"ES": {8}}
	want(121829, ByMatch, "the near one is not on Disney+ either")
}

// "They're Here" (HBO Max, 29 December 2026): six films by that name and no
// provider data for any. The one that just came out is it.
func TestAutoServiceNewNamesake(t *testing.T) {
	film := func(id int, released string, runtime int) Title {
		return Title{Kind: Movie, TMDB: id, Title: "They're Here", Released: released, Year: yearOf(released), Runtime: runtime}
	}
	doc := film(1736525, "2026-09-07", 25)
	old := []Title{film(1697671, "2025-09-26", 13), film(816538, "2020-03-04", 12), film(1276026, "2024-06-08", 74), film(388421, "2014-06-01", 0)}
	next := film(1852016, "2027-01-01", 4)
	sess := func(at string) *model.Session {
		s := hboAt("They're Here", 4*time.Minute)
		s.StartedAt, _ = time.Parse(time.DateOnly, at)
		return s
	}
	for name, c := range map[string]struct {
		films  []Title
		played string
		want   int
	}{
		"the new one":            {append([]Title{doc, next}, old...), "2026-12-30", doc.TMDB},
		"two new ones":           {append([]Title{doc, film(5, "2026-05-01", 90)}, old...), "2026-12-30", 0},
		"none is new":            {old, "2026-12-30", 0},
		"one without a date":     {append([]Title{doc, film(6, "", 90)}, old...), "2026-12-30", 0},
		"years later, no longer": {append([]Title{doc}, old...), "2028-12-30", 0},
	} {
		cat := &providerCatalog{fakeCatalog: &fakeCatalog{titles: map[string]Title{}, searches: map[string][]Title{"They're Here": c.films}}}
		for _, f := range c.films {
			cat.titles[fmt.Sprintf("movie:%d", f.TMDB)] = f
		}
		id := &Identifier{Catalog: cat, Region: "MX"}
		it, how, err := id.Auto(context.Background(), store.LocalUserID, sess(c.played))
		if err != nil {
			t.Fatal(err)
		}
		if got := it; (got == nil) != (c.want == 0) || (got != nil && (got.TMDB != c.want || how != ByService)) {
			t.Errorf("%s: want %d, got %+v %q", name, c.want, it, how)
		}
	}
}

// alsoCatalog knows films by their name in other countries.
type alsoCatalog struct {
	*providerCatalog
	also []Title
}

func (c alsoCatalog) FilmsAlsoNamed(context.Context, string) ([]Title, error) { return c.also, nil }

// The British Prime calls 2nd Chance (2022) "Bulletproof", and the search
// does not say so. Mexico's Prime has Bulletproof Monk, and Canada's another
// Bulletproof: neither can be taken for it.
func TestAutoServiceNameOfAnotherCountry(t *testing.T) {
	monk := Title{Kind: Movie, TMDB: 11817, Title: "Bulletproof Monk", Year: 2003}
	old := Title{Kind: Movie, TMDB: 87533, Title: "Bulletproof", Year: 1988}
	other := Title{Kind: Movie, TMDB: 10723, Title: "Bulletproof", Year: 1996}
	doc := Title{Kind: Movie, TMDB: 901511, Title: "2nd Chance", Year: 2022}
	pc := &providerCatalog{
		fakeCatalog: &fakeCatalog{
			titles:   map[string]Title{"movie:11817": monk, "movie:87533": old, "movie:10723": other, "movie:901511": doc},
			searches: map[string][]Title{"Bulletproof": {other, monk, old}},
		},
		where: map[string]map[string][]int{
			"movie:11817": {"MX": {119}}, "movie:87533": {"CA": {119}},
			"movie:10723": {"DE": {28}}, "movie:901511": {"GB": {9}},
		},
	}
	sess := hboAt("Bulletproof", time.Minute)
	sess.App.ID = "com.amazon.amazonvideo.livingroom"
	auto := func(also ...Title) int {
		t.Helper()
		id := &Identifier{Catalog: alsoCatalog{pc, also}, Region: "MX"}
		it, _, err := id.Auto(context.Background(), store.LocalUserID, sess)
		if err != nil {
			t.Fatal(err)
		}
		if it == nil {
			return 0
		}
		return it.TMDB
	}
	if got := auto(doc); got != 0 {
		t.Errorf("two films go by that name on Prime: got %d, want to be asked", got)
	}
	if got := auto(); got != old.TMDB {
		t.Errorf("the only one on Prime anywhere: got %d", got)
	}
	pc.where["movie:87533"] = map[string][]int{"DE": {28}}
	if got := auto(); got != 0 {
		t.Errorf("a name that only shares a word: got %d", got)
	}
}
