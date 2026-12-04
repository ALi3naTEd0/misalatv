package store

import (
	"context"
	"fmt"
	"time"
)

// Watched is a viewing brought in from another app (Letterboxd, IMDb, TV
// Time, a CSV). Season and Episode are 0 for a film or a show as a whole.
type Watched struct {
	Source    string
	Kind      string // movie | show
	TMDB      int
	Season    int
	Episode   int
	Title     string
	Year      int
	WatchedAt time.Time // zero: the app did not say when
}

// Rating is your rating of a film or show, 1–10. Source "" is one you gave
// in Couchlog.
type Rating struct {
	Kind    string
	TMDB    int
	Rating  int
	Title   string
	Year    int
	Source  string
	RatedAt time.Time
}

// AddWatched stores viewings from an import; one already there is kept.
func (s *Store) AddWatched(ctx context.Context, userID int64, ws []Watched) (added int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(ctx, `INSERT INTO imported(user_id, source, kind, tmdb, season, episode, title, year, watched_at)
		VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, fmt.Errorf("store: %w", err)
	}
	defer st.Close()
	for _, w := range ws {
		at := int64(0)
		if !w.WatchedAt.IsZero() {
			at = ms(w.WatchedAt)
		}
		r, err := st.ExecContext(ctx, userID, w.Source, w.Kind, w.TMDB, w.Season, w.Episode, w.Title, w.Year, at)
		if err != nil {
			return 0, fmt.Errorf("store: %w", err)
		}
		n, _ := r.RowsAffected()
		added += int(n)
	}
	return added, tx.Commit()
}

// AllWatched is everything imported, oldest first.
func (s *Store) AllWatched(ctx context.Context, userID int64) ([]Watched, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, kind, tmdb, season, episode, title, year, watched_at
		FROM imported WHERE user_id = ? ORDER BY watched_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []Watched
	for rows.Next() {
		var w Watched
		var at int64
		if err := rows.Scan(&w.Source, &w.Kind, &w.TMDB, &w.Season, &w.Episode, &w.Title, &w.Year, &at); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		if at > 0 {
			w.WatchedAt = fromMS(at)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// ImportCount is how much each import brought in.
type ImportCount struct {
	Source   string `json:"source"`
	Movies   int    `json:"movies"`
	Shows    int    `json:"shows"`
	Episodes int    `json:"episodes"`
	Ratings  int    `json:"ratings"`
}

// ImportCounts says, per source, what is stored from it.
func (s *Store) ImportCounts(ctx context.Context, userID int64) ([]ImportCount, error) {
	by := map[string]*ImportCount{}
	var order []string
	get := func(src string) *ImportCount {
		c := by[src]
		if c == nil {
			c = &ImportCount{Source: src}
			by[src] = c
			order = append(order, src)
		}
		return c
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source,
		COUNT(DISTINCT CASE WHEN kind = 'movie' THEN tmdb END),
		COUNT(DISTINCT CASE WHEN kind = 'show' THEN tmdb END),
		COUNT(DISTINCT CASE WHEN kind = 'show' AND episode > 0 THEN tmdb || ':' || season || ':' || episode END)
		FROM imported WHERE user_id = ? GROUP BY source ORDER BY source`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	for rows.Next() {
		var src string
		var m, sh, e int
		if err := rows.Scan(&src, &m, &sh, &e); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: %w", err)
		}
		c := get(src)
		c.Movies, c.Shows, c.Episodes = m, sh, e
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, `SELECT source, COUNT(*) FROM ratings WHERE user_id = ? AND source != '' GROUP BY source ORDER BY source`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var src string
		var n int
		if err := rows.Scan(&src, &n); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		get(src).Ratings = n
	}
	out := make([]ImportCount, 0, len(order))
	for _, src := range order {
		out = append(out, *by[src])
	}
	return out, rows.Err()
}

// RemoveImport forgets everything one import brought in: its viewings and
// its ratings (not ones you gave in Couchlog).
func (s *Store) RemoveImport(ctx context.Context, userID int64, source string) error {
	if source == "" {
		return fmt.Errorf("store: no source")
	}
	if err := s.exec(ctx, "DELETE FROM imported WHERE user_id = ? AND source = ?", userID, source); err != nil {
		return err
	}
	return s.exec(ctx, "DELETE FROM ratings WHERE user_id = ? AND source = ?", userID, source)
}

// Ratings are all your ratings, newest first.
func (s *Store) Ratings(ctx context.Context, userID int64) ([]Rating, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, tmdb, rating, title, year, source, rated_at
		FROM ratings WHERE user_id = ? ORDER BY rated_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []Rating
	for rows.Next() {
		var r Rating
		var at int64
		if err := rows.Scan(&r.Kind, &r.TMDB, &r.Rating, &r.Title, &r.Year, &r.Source, &at); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		r.RatedAt = fromMS(at)
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetRating stores a rating. One you gave in Couchlog (Source "") always
// wins; an imported one replaces only another imported one.
func (s *Store) SetRating(ctx context.Context, userID int64, r Rating) error {
	if r.Rating < 1 || r.Rating > 10 {
		return fmt.Errorf("store: a rating is 1 to 10")
	}
	q := `INSERT INTO ratings(user_id, kind, tmdb, rating, title, year, source, rated_at) VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT (user_id, kind, tmdb) DO UPDATE SET rating = excluded.rating, title = excluded.title,
		year = excluded.year, source = excluded.source, rated_at = excluded.rated_at`
	if r.Source != "" {
		q += " WHERE ratings.source != ''"
	}
	return s.exec(ctx, q, userID, r.Kind, r.TMDB, r.Rating, r.Title, r.Year, r.Source, ms(r.RatedAt))
}

// RemoveRating forgets your rating of a title.
func (s *Store) RemoveRating(ctx context.Context, userID int64, kind string, tmdb int) error {
	return s.exec(ctx, "DELETE FROM ratings WHERE user_id = ? AND kind = ? AND tmdb = ?", userID, kind, tmdb)
}
