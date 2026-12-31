package api

import (
	"net/http"
	"strconv"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// Facts is a title's "More info": who made it, who is in it and what it is.
type Facts struct {
	Overview  string   `json:"overview,omitempty"`
	Directors []string `json:"directors,omitempty"`
	Creators  []string `json:"creators,omitempty"`
	Writers   []string `json:"writers,omitempty"`
	Cast      []Person `json:"cast,omitempty"`
	Genres    []string `json:"genres,omitempty"`
	Countries []string `json:"countries,omitempty"` // ISO codes
	Language  string   `json:"language,omitempty"`  // ISO code
	Original  string   `json:"original_title,omitempty"`
	Rated     string   `json:"rated,omitempty"`
	Networks  []string `json:"networks,omitempty"`
	Released  string   `json:"released,omitempty"` // YYYY-MM-DD
	Runtime   int      `json:"runtime_min,omitempty"`
	Seasons   int      `json:"seasons,omitempty"`
	Episodes  int      `json:"episodes,omitempty"`
	Ended     bool     `json:"ended,omitempty"`
	Rating    float64  `json:"rating,omitempty"` // TMDB's, out of 10
}

// Person is someone in the cast.
type Person struct {
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`
	Photo string `json:"photo,omitempty"`
}

// facts answers GET /api/v1/facts/{kind}/{tmdb} from TMDB. Kind is movie or
// show (or tv).
func (a *API) facts(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("tmdb"))
	k := map[string]identify.Kind{"movie": identify.Movie, "show": identify.Show, "tv": identify.Show}[r.PathValue("kind")]
	if err != nil || id <= 0 || k == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var c identify.FactsCatalog
	if a.Ident != nil {
		c, _ = a.Ident.Catalog.(identify.FactsCatalog)
	}
	if c == nil {
		http.Error(w, "needs a TMDB key", http.StatusServiceUnavailable)
		return
	}
	f, err := c.Facts(r.Context(), k, id, a.Ident.Region)
	if err != nil {
		http.Error(w, "TMDB did not answer", http.StatusBadGateway)
		return
	}
	out := Facts{Overview: f.Overview, Directors: f.Directors, Creators: f.Creators, Writers: f.Writers, Genres: f.Genres,
		Countries: f.Countries, Language: f.Language, Original: f.Original, Rated: f.Rated, Networks: f.Networks, Released: f.Released,
		Runtime: f.Runtime, Seasons: f.Seasons, Episodes: f.Episodes, Ended: f.Ended, Rating: f.Rating}
	for _, p := range f.Cast {
		out.Cast = append(out.Cast, Person(p))
	}
	w.Header().Set("Cache-Control", "max-age=3600")
	writeJSON(w, out)
}
