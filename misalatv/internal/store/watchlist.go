package store

import (
	"context"
	"fmt"
	"time"
)

// Want is a title on your list.
type Want struct {
	Kind    string // movie | show
	TMDB    int
	Title   string
	Year    int
	AddedAt time.Time
}

// Watchlist is the list kept in MiSalaTV, newest first.
func (s *Store) Watchlist(ctx context.Context, userID int64) ([]Want, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, tmdb, title, year, added_at FROM watchlist
		WHERE user_id = ? ORDER BY added_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []Want
	for rows.Next() {
		var w Want
		var at int64
		if err := rows.Scan(&w.Kind, &w.TMDB, &w.Title, &w.Year, &at); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		w.AddedAt = fromMS(at)
		out = append(out, w)
	}
	return out, rows.Err()
}

// AddWant puts a title on your list (again: keeps the first time added).
func (s *Store) AddWant(ctx context.Context, userID int64, w Want, now time.Time) error {
	return s.exec(ctx, `INSERT INTO watchlist(user_id, kind, tmdb, title, year, added_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT (user_id, kind, tmdb) DO UPDATE SET title = excluded.title, year = excluded.year`,
		userID, w.Kind, w.TMDB, w.Title, w.Year, ms(now))
}

// RemoveWant takes a title off your list in MiSalaTV.
func (s *Store) RemoveWant(ctx context.Context, userID int64, kind string, tmdb int) error {
	return s.exec(ctx, "DELETE FROM watchlist WHERE user_id = ? AND kind = ? AND tmdb = ?", userID, kind, tmdb)
}

// Arrivals records which of your services a title is on now and returns
// since when each has had it. The first look at a title counts as zero
// time for what is there already (it did not just arrive); a service that
// drops it is forgotten, so it can arrive again.
func (s *Store) Arrivals(ctx context.Context, userID int64, kind string, tmdb int, on []string, now time.Time) (map[string]time.Time, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT service, first_seen FROM availability
		WHERE user_id = ? AND kind = ? AND tmdb = ?`, userID, kind, tmdb)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	had := map[string]int64{}
	for rows.Next() {
		var svc string
		var at int64
		if err := rows.Scan(&svc, &at); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: %w", err)
		}
		had[svc] = at
	}
	rows.Close()
	_, looked := had[""]
	add := func(svc string, at int64) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO availability(user_id, kind, tmdb, service, first_seen) VALUES (?,?,?,?,?)`,
			userID, kind, tmdb, svc, at)
		return err
	}
	if !looked {
		if err := add("", ms(now)); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
	}
	out := map[string]time.Time{}
	keep := map[string]bool{"": true}
	for _, svc := range on {
		keep[svc] = true
		at, ok := had[svc]
		if !ok {
			at = ms(now)
			if !looked {
				at = 0
			}
			if err := add(svc, at); err != nil {
				return nil, fmt.Errorf("store: %w", err)
			}
		}
		out[svc] = fromMS(at)
	}
	for svc := range had {
		if !keep[svc] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM availability WHERE user_id = ? AND kind = ? AND tmdb = ? AND service = ?`,
				userID, kind, tmdb, svc); err != nil {
				return nil, fmt.Errorf("store: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	return out, nil
}
