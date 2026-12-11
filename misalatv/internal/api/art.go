package api

import (
	"net/http"
	"strconv"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// Art is a title's wide images, for the TV app's screen: the backdrop
// behind what is focused, and an episode's still on its Up next card.
type Art struct {
	Backdrop string `json:"backdrop,omitempty"`
	Still    string `json:"still,omitempty"`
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
	if t, err := a.Ident.Catalog.Get(r.Context(), k, id); err == nil {
		out.Backdrop = t.Backdrop
	}
	s, _ := strconv.Atoi(r.URL.Query().Get("season"))
	e, _ := strconv.Atoi(r.URL.Query().Get("episode"))
	if k == identify.Show && e > 0 {
		if eps, err := a.Ident.Catalog.Season(r.Context(), id, s); err == nil {
			for _, x := range eps {
				if x.Number == e {
					out.Still = x.Still
				}
			}
		}
	}
	w.Header().Set("Cache-Control", "max-age=3600")
	writeJSON(w, out)
}
