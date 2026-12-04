package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/importer"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// RatingView is your rating of a title and where it came from: "" (given in
// MiSalaTV), an import (letterboxd, imdb…), or a destination (trakt, simkl).
type RatingView struct {
	Rating int    `json:"rating"`
	Source string `json:"source,omitempty"`
	Title  string `json:"-"`
	Year   int    `json:"-"`
}

// Ratings is GET /api/v1/ratings.
type Ratings struct {
	Ratings map[string]RatingView `json:"ratings"` // "movie:603"
	// Send are the destinations your ratings also go to; CanSend the ones
	// that could (set up and able to keep ratings).
	Send    []string `json:"send"`
	CanSend []string `json:"can_send"`
}

const remoteRatingsTTL = 10 * time.Minute

type ratingsCache struct {
	mu  sync.Mutex
	at  time.Time
	out map[string]RatingView
}

// remoteRatings are your ratings on Trakt and Simkl (Trakt wins), read at
// most every ten minutes.
func (a *API) remoteRatings(ctx context.Context) map[string]RatingView {
	if a.Raters == nil {
		return nil
	}
	a.rc.mu.Lock()
	defer a.rc.mu.Unlock()
	if a.rc.out != nil && a.now().Sub(a.rc.at) < remoteRatingsTTL {
		return a.rc.out
	}
	out := map[string]RatingView{}
	rs := a.Raters()
	for i := len(rs) - 1; i >= 0; i-- { // the first destination wins
		m, err := rs[i].Ratings(ctx)
		if err != nil {
			if a.Log != nil {
				a.Log.Warn("ratings: reading", "destination", rs[i].Name(), "err", err)
			}
			continue
		}
		for _, v := range m {
			out[fmt.Sprintf("%s:%d", v.Kind, v.TMDB)] = RatingView{Rating: v.Rating, Source: rs[i].Name(), Title: v.Title, Year: v.Year}
		}
	}
	a.rc.out, a.rc.at = out, a.now()
	return out
}

// allRatings: yours in MiSalaTV and imported, then Trakt's and Simkl's for
// titles without one.
func (a *API) allRatings(ctx context.Context) (map[string]RatingView, error) {
	own, err := a.Store.Ratings(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	out := map[string]RatingView{}
	for k, v := range a.remoteRatings(ctx) {
		out[k] = v
	}
	for _, r := range own {
		k := fmt.Sprintf("%s:%d", r.Kind, r.TMDB)
		if r.Source != "" {
			if _, remote := out[k]; remote {
				continue // a rating you keep on Trakt is newer than an old import
			}
		}
		out[k] = RatingView{Rating: r.Rating, Source: r.Source, Title: r.Title, Year: r.Year}
	}
	return out, nil
}

func (a *API) raters() map[string]sink.Rater {
	out := map[string]sink.Rater{}
	if a.Raters != nil {
		for _, r := range a.Raters() {
			out[r.Name()] = r
		}
	}
	return out
}

func (a *API) sendTo(ctx context.Context) []string {
	var out []string
	for name := range a.raters() {
		if v, _ := a.Store.Setting(ctx, store.LocalUserID, "rate:"+name, ""); v == "1" {
			out = append(out, name)
		}
	}
	return sortStrings(out)
}

func sortStrings(s []string) []string {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	return s
}

func (a *API) ratings(w http.ResponseWriter, r *http.Request) {
	all, err := a.allRatings(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	can := []string{}
	for name := range a.raters() {
		can = append(can, name)
	}
	send := a.sendTo(r.Context())
	if send == nil {
		send = []string{}
	}
	writeJSON(w, Ratings{Ratings: all, Send: send, CanSend: sortStrings(can)})
}

func titleRef(r *http.Request) (string, int, bool) {
	kind := r.PathValue("kind")
	n, err := strconv.Atoi(r.PathValue("tmdb"))
	return kind, n, (kind == "movie" || kind == "show") && err == nil && n > 0
}

// rate is PUT /api/v1/ratings/{kind}/{tmdb} {rating 1–10, title, year}.
// It also goes to the destinations you chose in Settings (none by default).
func (a *API) rate(w http.ResponseWriter, r *http.Request) {
	kind, id, ok := titleRef(r)
	var req struct {
		Rating int    `json:"rating"`
		Title  string `json:"title"`
		Year   int    `json:"year"`
	}
	if !ok {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Rating < 1 || req.Rating > 10 {
		badRequest(w, "rating: 1 to 10 (half stars out of five)")
		return
	}
	if err := a.Store.SetRating(r.Context(), store.LocalUserID, store.Rating{Kind: kind, TMDB: id, Rating: req.Rating,
		Title: strings.TrimSpace(req.Title), Year: req.Year, RatedAt: a.now()}); err != nil {
		a.fail(w, err)
		return
	}
	a.ratedChanged(r.Context(), kind, id, req.Rating)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) unrate(w http.ResponseWriter, r *http.Request) {
	kind, id, ok := titleRef(r)
	if !ok {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	if err := a.Store.RemoveRating(r.Context(), store.LocalUserID, kind, id); err != nil {
		a.fail(w, err)
		return
	}
	a.ratedChanged(r.Context(), kind, id, 0)
	w.WriteHeader(http.StatusNoContent)
}

// ratedChanged sends the rating on and lets For you see it.
func (a *API) ratedChanged(ctx context.Context, kind string, id, rating int) {
	a.fy.mu.Lock()
	a.fy.out = nil
	a.fy.mu.Unlock()
	rs := a.raters()
	for _, name := range a.sendTo(ctx) {
		rt := rs[name]
		a.rc.mu.Lock()
		if a.rc.out != nil {
			k := fmt.Sprintf("%s:%d", kind, id)
			if rating > 0 {
				a.rc.out[k] = RatingView{Rating: rating, Source: name}
			} else {
				delete(a.rc.out, k)
			}
		}
		a.rc.mu.Unlock()
		go func() {
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			if err := rt.Rate(c, kind, id, rating); err != nil && a.Log != nil {
				a.Log.Warn("ratings: sending", "destination", name, "err", err)
			}
		}()
	}
}

// ImportJob is an import being matched to TMDB, or the last one.
type ImportJob struct {
	Source   string     `json:"source"`
	State    string     `json:"state"` // matching | done | failed
	Titles   int        `json:"titles"`
	Done     int        `json:"done"`
	Watched  int        `json:"watched"`
	Ratings  int        `json:"ratings"`
	Missed   []string   `json:"missed,omitempty"` // the first 50 titles not found
	MissedN  int        `json:"missed_count"`
	Error    string     `json:"error,omitempty"`
	Finished *time.Time `json:"finished,omitempty"`
}

type importJob struct {
	mu sync.Mutex
	v  ImportJob
}

// ImportState is GET /api/v1/import.
type ImportState struct {
	Job     *ImportJob          `json:"job,omitempty"`
	Imports []store.ImportCount `json:"imports"`
}

const maxImport = 64 << 20

// startImport is POST /api/v1/import with the export as "file".
func (a *API) startImport(w http.ResponseWriter, r *http.Request) {
	if a.Ident == nil {
		http.Error(w, "importing needs TMDB (Settings)", http.StatusConflict)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImport+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		badRequest(w, "send the exported file as \"file\" (up to 64 MB)")
		return
	}
	defer f.Close()
	data := make([]byte, 0, hdr.Size)
	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		data = append(data, buf[:n]...)
		if err != nil {
			break
		}
	}
	p, err := importer.Parse(hdr.Filename, data)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	a.ij.Lock()
	if a.job != nil && a.job.state() == "matching" {
		a.ij.Unlock()
		http.Error(w, "an import is already running", http.StatusConflict)
		return
	}
	job := &importJob{v: ImportJob{Source: p.Source, State: "matching"}}
	a.job = job
	a.ij.Unlock()
	var cat importer.Catalog = a.Ident.Catalog
	if u, ok := a.Ident.Catalog.(interface{ Uncached() identify.Catalog }); ok {
		cat = u.Uncached() // an import's lookups are not kept for replays
	}
	go a.runImport(job, cat, p)
	w.WriteHeader(http.StatusAccepted)
	writeJSON(w, map[string]any{"source": p.Source, "rows": len(p.Rows)})
}

func (j *importJob) state() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.v.State
}

func (a *API) runImport(job *importJob, cat importer.Catalog, p importer.Parsed) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	res := importer.Match(ctx, cat, p, a.now(), func(done, total int) {
		job.mu.Lock()
		job.v.Done, job.v.Titles = done, total
		job.mu.Unlock()
	})
	added, err := a.Store.AddWatched(ctx, store.LocalUserID, res.Watched)
	rated := 0
	if err == nil {
		for _, rt := range res.Ratings {
			if err = a.Store.SetRating(ctx, store.LocalUserID, rt); err != nil {
				break
			}
			rated++
		}
	}
	now := a.now()
	job.mu.Lock()
	job.v.State, job.v.Watched, job.v.Ratings, job.v.MissedN, job.v.Finished = "done", added, rated, len(res.Missed), &now
	seen := map[string]bool{}
	for _, m := range res.Missed {
		name := m.Title
		if name == "" {
			name = m.IMDb + m.TVDB
		}
		if m.Year > 0 {
			name += fmt.Sprintf(" (%d)", m.Year)
		}
		if !seen[name] && len(job.v.Missed) < 50 {
			seen[name] = true
			job.v.Missed = append(job.v.Missed, name)
		}
	}
	if err != nil {
		job.v.State, job.v.Error = "failed", err.Error()
	}
	job.mu.Unlock()
	a.fy.mu.Lock()
	a.fy.out = nil
	a.fy.mu.Unlock()
	if a.Log != nil {
		a.Log.Info("import", "source", p.Source, "rows", len(p.Rows), "watched", added, "ratings", rated, "missed", len(res.Missed), "err", err)
	}
}

func (a *API) importState(w http.ResponseWriter, r *http.Request) {
	// the job first: a job that says done has stored all it brought
	var out ImportState
	a.ij.Lock()
	job := a.job
	a.ij.Unlock()
	if job != nil {
		job.mu.Lock()
		cp := job.v
		job.mu.Unlock()
		out.Job = &cp
	}
	counts, err := a.Store.ImportCounts(r.Context(), store.LocalUserID)
	if err != nil {
		a.fail(w, err)
		return
	}
	if counts == nil {
		counts = []store.ImportCount{}
	}
	out.Imports = counts
	writeJSON(w, out)
}

func (a *API) removeImport(w http.ResponseWriter, r *http.Request) {
	src := r.PathValue("source")
	switch src {
	case "letterboxd", "imdb", "tvtime", "csv":
	default:
		badRequest(w, "unknown import")
		return
	}
	if err := a.Store.RemoveImport(r.Context(), store.LocalUserID, src); err != nil {
		a.fail(w, err)
		return
	}
	a.fy.mu.Lock()
	a.fy.out = nil
	a.fy.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
