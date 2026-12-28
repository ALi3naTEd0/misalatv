package api

import (
	"net/http"
	"strconv"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// Art is how a title looks on the TV app's screen: the backdrop behind
// what is focused, its logo and facts in the header, and an episode's still
// on its Up next card.
type Art struct {
	Backdrop string   `json:"backdrop,omitempty"`
	Still    string   `json:"still,omitempty"`
	Plain    string   `json:"plain_poster,omitempty"` // a poster with no words on it
	Logo     string   `json:"logo,omitempty"`         // the title as drawn, a PNG with no background
	Overview string   `json:"overview,omitempty"`     // the episode's when one is asked for and it has one
	Genres   []string `json:"genres,omitempty"`
	Rating   float64  `json:"rating,omitempty"` // TMDB's, out of 10
	Year     int      `json:"year,omitempty"`
	Runtime  int      `json:"runtime_min,omitempty"` // the film's, or the episode's
	Seasons  int      `json:"seasons,omitempty"`
}

// art answers GET /api/v1/art/{kind}/{tmdb}[?season=&episode=] from TMDB
// (its answers are cached for hours). Kind is movie or show (or tv).
func (a *API) art(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("tmdb"))
	k := map[string]identify.Kind{"movie": identify.Movie, "show": identify.Show, "tv": identify.Show}[r.PathValue("kind")]
	if err != nil || id <= 0 || k == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	out := Art{}
	if a.Ident == nil || a.Ident.Catalog == nil {
		writeJSON(w, out)
		return
	}
	looked := false
	if c, ok := a.Ident.Catalog.(identify.LookCatalog); ok {
		if l, err := c.Look(r.Context(), k, id); err == nil {
			looked = true
			out = Art{Backdrop: l.Backdrop, Plain: l.Plain, Logo: l.Logo, Overview: l.Overview, Genres: l.Genres,
				Rating: l.Rating, Year: l.Year, Runtime: l.Runtime, Seasons: l.Seasons}
		}
	}
	if !looked {
		if t, err := a.Ident.Catalog.Get(r.Context(), k, id); err == nil {
			out.Backdrop = t.Backdrop
		}
	}
	s, _ := strconv.Atoi(r.URL.Query().Get("season"))
	e, _ := strconv.Atoi(r.URL.Query().Get("episode"))
	if k == identify.Show && e > 0 {
		if eps, err := a.Ident.Catalog.Season(r.Context(), id, s); err == nil {
			for _, x := range eps {
				if x.Number == e {
					out.Still, out.Runtime = x.Still, x.Runtime
					if x.Overview != "" {
						out.Overview = x.Overview
					}
				}
			}
		}
	}
	w.Header().Set("Cache-Control", "max-age=3600")
	writeJSON(w, out)
}
