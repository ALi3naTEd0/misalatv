package store

import (
	"context"
	"fmt"
)

// Revision changes when the history a person sees changes: a session opened,
// closed, hidden or moved to another profile, a title identified, corrected
// or confirmed, a send's result,
// a title found on Trakt or Simkl. It leaves out what every poll of an open
// session writes (played time, position, quality), so an open dashboard
// reloads the history on real changes only.
func (s *Store) Revision(ctx context.Context) (string, error) {
	var rev string
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) || '.' || COALESCE(MAX(id), 0) || '.' || COALESCE(SUM(state = 'closed'), 0) || '.' ||
			COALESCE(SUM(id * (hidden = 'ignored') + 3 * id * (hidden = 'short') + 7 * id * user_id), 0) FROM sessions)
		|| '/' ||
		(SELECT COUNT(*) || '.' || COALESCE(MAX(id), 0) || '.' || COUNT(replaced_at) || '.' || COALESCE(SUM(guessed), 0) FROM items)
		|| '/' ||
		(SELECT COUNT(*) || '.' || COALESCE(MAX(updated_at), 0) FROM deliveries)
		|| '/' || (SELECT COUNT(*) FROM matches)`).Scan(&rev)
	if err != nil {
		return "", fmt.Errorf("store: %w", err)
	}
	return rev, nil
}
