package identify

import (
	"context"
	"fmt"
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/model"
	"github.com/ALi3naTEd0/couchlog/internal/store"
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
