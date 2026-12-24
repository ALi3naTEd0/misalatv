package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Device is a TV, box or server as the dashboard shows it.
type Device struct {
	ID   int64
	Kind string // androidtv | plex | browser | ...
	Name string // as shown: the name you gave it, or the one it was linked as
	// Linked is the name it was linked as, when you gave it another.
	Linked string
}

// Devices returns the user's devices by id.
func (s *Store) Devices(ctx context.Context, userID int64) (map[int64]Device, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, kind, name, label FROM devices WHERE user_id = ?", userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[int64]Device{}
	for rows.Next() {
		var d Device
		var label string
		if err := rows.Scan(&d.ID, &d.Kind, &d.Name, &label); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		if label != "" {
			d.Name, d.Linked = label, d.Name
		}
		out[d.ID] = d
	}
	return out, rows.Err()
}

// ErrNoBrowser: no browser has that id.
var ErrNoBrowser = errors.New("store: no such browser")

// RenameBrowser gives a browser the name it is shown with, everywhere and
// for what it already played too; "" = the one it was linked as. Only what
// is shown changes: the extension's link goes by the name it was linked as.
func (s *Store) RenameBrowser(ctx context.Context, id int64, label string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE devices SET label = CASE WHEN name = ? THEN '' ELSE ? END
		WHERE id = ? AND kind = 'browser'`, label, label, id)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNoBrowser
	}
	return nil
}

// SessionsSince returns the user's sessions that started at or after since,
// plus any still open, newest first.
func (s *Store) SessionsSince(ctx context.Context, userID int64, since time.Time) ([]*model.Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+sessionCols+` FROM sessions
		WHERE user_id = ? AND (started_at >= ? OR state = 'open') ORDER BY started_at DESC`, userID, ms(since))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []*model.Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// OpenSessions returns the user's open sessions, newest first.
func (s *Store) OpenSessions(ctx context.Context, userID int64) ([]*model.Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+sessionCols+` FROM sessions
		WHERE user_id = ? AND state = 'open' ORDER BY started_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []*model.Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// Deliveries returns one item's status with every destination.
func (s *Store) Deliveries(ctx context.Context, itemID int64) ([]model.Delivery, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT sink, status, error, attempts, updated_at FROM deliveries
		WHERE item_id = ? ORDER BY sink`, itemID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []model.Delivery
	for rows.Next() {
		d := model.Delivery{ItemID: itemID}
		var status string
		var updated int64
		if err := rows.Scan(&d.Sink, &status, &d.Error, &d.Attempts, &updated); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		d.Status, d.UpdatedAt = model.DeliveryStatus(status), fromMS(updated)
		out = append(out, d)
	}
	return out, rows.Err()
}

// WatchedEpisodes returns the (season, episode) pairs of a show in the
// user's history.
func (s *Store) WatchedEpisodes(ctx context.Context, userID int64, tmdb int) (map[[2]int]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.season, i.episode FROM items i JOIN sessions s ON s.id = i.session_id
		WHERE s.user_id = ? AND i.tmdb = ? AND i.kind = 'episode' AND i.replaced_at IS NULL
		AND i.season IS NOT NULL AND i.episode IS NOT NULL AND NOT `+glimpse, userID, tmdb)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[[2]int]bool{}
	for rows.Next() {
		var se, ep int
		if err := rows.Scan(&se, &ep); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[[2]int{se, ep}] = true
	}
	return out, rows.Err()
}

// glimpse is SQL (sessions s, items i) for a title that barely showed: the app
// went on to it by itself and you stopped it, or it was opened by mistake.
// Under a tenth of its length, within 2 to 5 minutes, both played and in
// position. Not one Trakt or Simkl took as watched, nor one the app went on
// from to the next by itself (that one ended).
const glimpse = `(MAX(s.played_ms, COALESCE(s.position_ms, 0)) < MIN(300000, MAX(120000, COALESCE(i.runtime_min, 0) * 6000))
	AND NOT EXISTS (SELECT 1 FROM deliveries d WHERE d.item_id = i.id AND d.status = 'added')
	AND NOT EXISTS (SELECT 1 FROM sessions n WHERE n.auto_next_from = s.id))`

// Glimpses are the ids of the items that barely showed: they stay in your
// history, but say nothing of what you watch.
func (s *Store) Glimpses(ctx context.Context, userID int64) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id FROM items i JOIN sessions s ON s.id = i.session_id
		WHERE s.user_id = ? AND i.replaced_at IS NULL AND `+glimpse, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// FirstSession is when the user's oldest session started, or nil.
func (s *Store) FirstSession(ctx context.Context, userID int64) (*time.Time, error) {
	var v sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT MIN(started_at) FROM sessions WHERE user_id = ?", userID).Scan(&v); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	if !v.Valid {
		return nil, nil
	}
	t := fromMS(v.Int64)
	return &t, nil
}

// LastUsed returns, per app id, when a session you did not hide last
// started on it.
func (s *Store) LastUsed(ctx context.Context, userID int64) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT app_id, MAX(started_at) FROM sessions
		WHERE user_id = ? AND hidden = '' GROUP BY app_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var app string
		var at int64
		if err := rows.Scan(&app, &at); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[app] = fromMS(at)
	}
	return out, rows.Err()
}

// ServiceDevices returns, per app id, the devices it was watched on.
func (s *Store) ServiceDevices(ctx context.Context, userID int64) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT s.app_id, COALESCE(NULLIF(d.label, ''), d.name) FROM sessions s
		JOIN devices d ON d.id = s.device_id WHERE s.user_id = ? AND s.hidden = ''`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var app, dev string
		if err := rows.Scan(&app, &dev); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[app] = append(out[app], dev)
	}
	return out, rows.Err()
}

// UnidentifiedWithHint returns the sessions started after since that have
// no item yet but a title the device published, oldest first: what
// automatic identification can try again (after a restart, or a new rule).
func (s *Store) UnidentifiedWithHint(ctx context.Context, userID int64, since time.Time) ([]*model.Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+sessionCols+` FROM sessions WHERE user_id = ? AND hidden <> 'ignored'
		AND hint_title <> '' AND started_at > ? AND NOT EXISTS (SELECT 1 FROM items WHERE session_id = sessions.id
		AND replaced_at IS NULL) ORDER BY started_at`, userID, ms(since))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []*model.Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// DevicesWithSessions returns the ids of devices that have recorded at
// least one session (so they were connected and paired at some point).
func (s *Store) DevicesWithSessions(ctx context.Context) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT device_id FROM sessions")
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}
