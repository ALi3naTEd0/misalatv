package server

import (
	"context"
	"slices"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
)

// posterLoop fills missing posters every two minutes; a title without any
// is retried every six hours.
func (s *Server) posterLoop(ctx context.Context) {
	tried := map[int64]time.Time{}
	for {
		if n, err := s.FillPosters(ctx, tried); err != nil {
			s.Log.Warn("posters", "err", err)
		} else if n > 0 {
			s.Log.Info("posters filled", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
	}
}

// FillPosters gives a poster to recent items without one: TMDB again, then
// IMDb (see identify.Identifier.Poster). tried remembers attempts.
func (s *Server) FillPosters(ctx context.Context, tried map[int64]time.Time) (int, error) {
	items, err := s.Store.ItemsWithoutPoster(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if time.Since(tried[it.ID]) < 6*time.Hour {
			continue
		}
		tried[it.ID] = time.Now()
		if p := s.Ident.Poster(ctx, it); p != "" {
			if err := s.Store.SetPoster(ctx, it.ID, p); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// fillRuntimes gives the week's episodes with no known length or name the
// ones EpisodeRuntimes have (TheTVDB, Trakt), each asked at most every 6
// hours: the progress bar, the title and the send need them.
func (s *Server) fillRuntimes(ctx context.Context, asked map[int64]time.Time) {
	s.playerRuntimes(ctx)
	s.fillFilmRuntimes(ctx, asked)
	if s.Ident == nil || len(s.Ident.EpisodeRuntimes) == 0 {
		return
	}
	items, err := s.Store.EpisodesMissingFacts(ctx, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return
	}
	for _, it := range items {
		if time.Since(asked[it.ID]) < 6*time.Hour {
			continue
		}
		asked[it.ID] = time.Now()
		f, from := s.Ident.FillRuntime(ctx, it)
		if m := f.Runtime; m > 0 && !f.Default && (it.RuntimeMinutes == 0 || it.RuntimeEstimated) {
			if err := s.Store.SetRuntime(ctx, it.ID, m); err == nil {
				s.Log.Info("episode length", "from", from, "item", it.ID, "tmdb", it.TMDB, "season", it.Season, "episode", it.Episode, "minutes", m)
			}
		}
		if name := model.EpisodeName(f.Name); name != "" && it.EpisodeTitle == "" {
			if err := s.Store.SetEpisodeTitle(ctx, it.ID, name); err == nil {
				s.Log.Info("episode name", "item", it.ID, "season", it.Season, "episode", it.Episode, "name", name)
			}
		}
	}
}

// fillFilmRuntimes gives the week's films with no length the one TMDB has
// since (a film out today gets it within days), or else, for a film played
// in Netflix, Netflix's own (its link on TMDB names it): the progress bar
// and the send need it. Each film is asked at most every 6 hours.
func (s *Server) fillFilmRuntimes(ctx context.Context, asked map[int64]time.Time) {
	if s.Ident == nil || s.Ident.Catalog == nil {
		return
	}
	films, err := s.Store.FilmsMissingRuntime(ctx, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return
	}
	for _, f := range films {
		if time.Since(asked[f.Item.ID]) < 6*time.Hour {
			continue
		}
		asked[f.Item.ID] = time.Now()
		t, err := s.Ident.Catalog.Get(ctx, identify.Movie, f.Item.TMDB)
		if err != nil {
			continue
		}
		m, from := t.Runtime, "TMDB"
		s.mu.Lock()
		nf := s.nf
		s.mu.Unlock()
		if id := netflix.TitleID(t.Homepage); m == 0 && id > 0 && nf != nil && slices.Contains(netflix.Apps, f.AppID) {
			v, err := nf.Metadata(ctx, id)
			switch {
			case err != nil:
				s.Log.Info("film length: Netflix gave none", "item", f.Item.ID, "netflix", id, "err", err)
			case v.Type != "movie" || v.Runtime <= 0:
				s.Log.Info("film length: Netflix gave none", "item", f.Item.ID, "netflix", id, "type", v.Type)
			default:
				m, from = (v.Runtime+30)/60, "Netflix"
			}
			if m == 0 {
				// asked again soon: Netflix answers once the title is in
				// the country it is asked from (a VPN switched back)
				asked[f.Item.ID] = time.Now().Add(-6*time.Hour + netflixRetry)
			}
		}
		if m <= 0 {
			continue
		}
		if err := s.Store.SetRuntime(ctx, f.Item.ID, m); err == nil {
			s.Log.Info("film length", "from", from, "item", f.Item.ID, "tmdb", f.Item.TMDB, "minutes", m)
		}
	}
}
