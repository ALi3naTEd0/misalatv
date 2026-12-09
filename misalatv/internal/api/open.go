package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// traktPages remembers the trakt.tv pages already found, so a link opens
// at once the second time.
type traktPages struct {
	mu sync.Mutex
	m  map[string]string
}

// openTrakt sends the browser to a title's own page on trakt.tv. The links
// point here because Trakt's site only knows TMDB ids through a search: the
// page is looked up with Trakt's API, and the search is the fallback.
func (a *API) openTrakt(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("type")
	tmdb, _ := strconv.Atoi(q.Get("tmdb"))
	s, _ := strconv.Atoi(q.Get("s"))
	e, _ := strconv.Atoi(q.Get("e"))
	if tmdb <= 0 || (kind != "movie" && kind != "show") {
		http.Error(w, "type and tmdb are needed", http.StatusBadRequest)
		return
	}
	dest := fmt.Sprintf("https://trakt.tv/search/tmdb/%d?id_type=%s", tmdb, kind)
	if a.TraktPage != nil {
		key := fmt.Sprintf("%s:%d:%d:%d", kind, tmdb, s, e)
		a.tp.mu.Lock()
		u, ok := a.tp.m[key]
		a.tp.mu.Unlock()
		if !ok {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			var err error
			u, err = a.TraktPage(ctx, kind, tmdb, s, e)
			cancel()
			if err == nil {
				a.tp.mu.Lock()
				if a.tp.m == nil {
					a.tp.m = map[string]string{}
				}
				a.tp.m[key] = u
				a.tp.mu.Unlock()
			} else if a.Log != nil {
				a.Log.Warn("trakt page", "tmdb", tmdb, "type", kind, "err", err)
			}
		}
		if u != "" {
			dest = u
		}
	}
	http.Redirect(w, r, dest, http.StatusFound)
}
