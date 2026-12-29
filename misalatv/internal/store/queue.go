package store

import (
	"context"
	"fmt"
	"time"
)

// Queued is a title you are going to watch next, and where.
type Queued struct {
	Kind    string // movie | show
	TMDB    int
	Title   string
	Year    int
	Service string // TMDB's name; "" = none chosen
	Country string
	How     string // stream | free | buy | plex
	AddedAt time.Time
}

// Queue is what you decided to watch, in your order.
func (s *Store) Queue(ctx context.Context, userID int64) ([]Queued, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, tmdb, title, year, service, country, how, added_at FROM queue
		WHERE user_id = ? ORDER BY pos, added_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []Queued
	for rows.Next() {
		var q Queued
		var at int64
		if err := rows.Scan(&q.Kind, &q.TMDB, &q.Title, &q.Year, &q.Service, &q.Country, &q.How, &at); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		q.AddedAt = fromMS(at)
		out = append(out, q)
	}
	return out, rows.Err()
}

// Enqueue puts a title last in the queue. One already there keeps its turn
// and takes the new place to watch it.
func (s *Store) Enqueue(ctx context.Context, userID int64, q Queued, now time.Time) error {
	return s.exec(ctx, `INSERT INTO queue(user_id, kind, tmdb, title, year, service, country, how, added_at, pos)
		VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9, (SELECT COALESCE(MAX(pos), 0) + 1 FROM queue WHERE user_id = ?1))
		ON CONFLICT (user_id, kind, tmdb) DO UPDATE SET title = excluded.title, year = excluded.year,
		service = excluded.service, country = excluded.country, how = excluded.how`,
		userID, q.Kind, q.TMDB, q.Title, q.Year, q.Service, q.Country, q.How, ms(now))
}

// Dequeue takes a title out of the queue.
func (s *Store) Dequeue(ctx context.Context, userID int64, kind string, tmdb int) error {
	return s.exec(ctx, "DELETE FROM queue WHERE user_id = ? AND kind = ? AND tmdb = ?", userID, kind, tmdb)
}

// OrderQueue puts these titles first, in this order (only Kind and TMDB
// count); others in the queue keep theirs after them.
func (s *Store) OrderQueue(ctx context.Context, userID int64, order []Queued) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE queue SET pos = pos + ? WHERE user_id = ?", len(order), userID); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	for i, q := range order {
		if _, err := tx.ExecContext(ctx, "UPDATE queue SET pos = ? WHERE user_id = ? AND kind = ? AND tmdb = ?",
			i+1, userID, q.Kind, q.TMDB); err != nil {
			return fmt.Errorf("store: %w", err)
		}
	}
	return tx.Commit()
}
