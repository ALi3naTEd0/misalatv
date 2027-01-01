package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MoveDevice puts a device in another profile: your own (LocalUserID) or
// the test one (TestUserID). From then on what it plays goes there; what it
// already recorded stays where it was recorded, so leaving test mode does
// not pour test plays into your history, stats or sends (nor taking a TV
// into test mode pull your history out). Its open session is closed: a
// session belongs to one profile.
func (s *Store) MoveDevice(ctx context.Context, kind, name string, to int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	var id, from int64
	err = tx.QueryRowContext(ctx, "SELECT id, user_id FROM devices WHERE kind = ? AND name = ? AND user_id IN (?, ?) ORDER BY user_id = ? LIMIT 1",
		kind, name, LocalUserID, TestUserID, to).Scan(&id, &from)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && from == to) {
		return nil // not recorded yet, or already there
	}
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE devices SET user_id = ? WHERE id = ?", to, id); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sessions SET state = 'closed', ended_at = COALESCE(ended_at, last_seen_at), live_position_ms = NULL
		WHERE device_id = ? AND state = 'open'`, id); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return tx.Commit()
}
