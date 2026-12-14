package store

import (
	"context"
	"fmt"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// matchRef is the id a title is kept under in matches ("" = it has none).
func matchRef(id model.Identity) string {
	if id.TMDB != 0 {
		return fmt.Sprint(id.TMDB)
	}
	return id.IMDb
}

// SetMatch records that a destination has the title (and its page there,
// when known), or with found false that it does not.
func (s *Store) SetMatch(ctx context.Context, sink string, id model.Identity, found bool, url string) error {
	ref := matchRef(id)
	if ref == "" {
		return nil
	}
	if !found {
		return s.exec(ctx, "DELETE FROM matches WHERE sink = ? AND kind = ? AND ref = ? AND season = ? AND episode = ?",
			sink, string(id.Kind), ref, id.Season, id.Episode)
	}
	return s.exec(ctx, `INSERT INTO matches(sink, kind, ref, season, episode, url) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET url = excluded.url WHERE excluded.url <> '' AND excluded.url <> url`,
		sink, string(id.Kind), ref, id.Season, id.Episode, url)
}

// Matches are the destinations that have the title, with its page there
// ("" = not known).
func (s *Store) Matches(ctx context.Context, id model.Identity) (map[string]string, error) {
	out := map[string]string{}
	ref := matchRef(id)
	if ref == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT sink, url FROM matches WHERE kind = ? AND ref = ? AND season = ? AND episode = ?",
		string(id.Kind), ref, id.Season, id.Episode)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, u string
		if err := rows.Scan(&k, &u); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[k] = u
	}
	return out, rows.Err()
}

// matchFrom keeps matches in step with what a destination said of an item.
func (s *Store) matchFrom(ctx context.Context, itemID int64, sink string, st model.DeliveryStatus) error {
	var found bool
	switch st {
	case model.Ready, model.Added:
		found = true
	case model.NotFound:
	default:
		return nil // says nothing about whether it is there
	}
	it, err := s.item(ctx, itemID)
	if err != nil {
		return err
	}
	return s.SetMatch(ctx, sink, it.Identity, found, "")
}

// SetItemMatch records that a destination has an item, and its page there
// when known, leaving its delivery as it is.
func (s *Store) SetItemMatch(ctx context.Context, itemID int64, sink, page string) error {
	it, err := s.item(ctx, itemID)
	if err != nil {
		return err
	}
	return s.SetMatch(ctx, sink, it.Identity, true, page)
}
