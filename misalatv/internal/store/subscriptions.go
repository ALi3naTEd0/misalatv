package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Subscription is what the user pays for one service.
type Subscription struct {
	Service    string
	PriceCents int64
	Currency   string // ISO 4217
	Period     string // month | year
	UpdatedAt  time.Time
}

var reCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

// Subscriptions returns the user's saved prices by service.
func (s *Store) Subscriptions(ctx context.Context, userID int64) (map[string]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT service, price_cents, currency, period, updated_at
		FROM subscriptions WHERE user_id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[string]Subscription{}
	for rows.Next() {
		var x Subscription
		var updated int64
		if err := rows.Scan(&x.Service, &x.PriceCents, &x.Currency, &x.Period, &updated); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		x.UpdatedAt = fromMS(updated)
		out[x.Service] = x
	}
	return out, rows.Err()
}

// SetSubscription saves a price; a nil sub (or price 0) forgets it.
func (s *Store) SetSubscription(ctx context.Context, userID int64, service string, sub *Subscription, now time.Time) error {
	if service == "" || len(service) > 80 {
		return errors.New("store: service name")
	}
	if sub == nil || sub.PriceCents == 0 {
		return s.exec(ctx, "DELETE FROM subscriptions WHERE user_id = ? AND service = ?", userID, service)
	}
	if sub.PriceCents < 0 || !reCurrency.MatchString(sub.Currency) || (sub.Period != "month" && sub.Period != "year") {
		return fmt.Errorf("store: subscription %+v", *sub)
	}
	return s.exec(ctx, `INSERT INTO subscriptions(user_id, service, price_cents, currency, period, updated_at)
		VALUES (?,?,?,?,?,?) ON CONFLICT (user_id, service) DO UPDATE SET price_cents = excluded.price_cents,
		currency = excluded.currency, period = excluded.period, updated_at = excluded.updated_at`,
		userID, service, sub.PriceCents, sub.Currency, sub.Period, ms(now))
}

// Setting returns a user setting, or def when unset.
func (s *Store) Setting(ctx context.Context, userID int64, key, def string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE user_id = ? AND key = ?", userID, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("store: %w", err)
	}
	return v, nil
}

// SetSetting saves a user setting.
func (s *Store) SetSetting(ctx context.Context, userID int64, key, value string) error {
	return s.exec(ctx, `INSERT INTO settings(user_id, key, value) VALUES (?,?,?)
		ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value`, userID, key, value)
}

// SetHidden hides a session from the history ("ignored") or shows it again
// (""). Hiding takes back out what reached Trakt or Simkl; showing sends
// it again.
func (s *Store) SetHidden(ctx context.Context, id int64, h model.Hidden, now time.Time) error {
	if h != model.Shown && h != model.Ignored {
		return fmt.Errorf("store: hidden %q", h)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE sessions SET hidden = ? WHERE id = ?", string(h), id)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSession
	}
	// Hidden is not yours: whatever reached Trakt or Simkl (sent, or
	// marked there by the live scrobble: skipped) is taken back out, and
	// what was on its way is too (a remove of nothing is done at once).
	// Shown again, it goes out again (the send checks first).
	q := `UPDATE deliveries SET status = 'remove', error = '', attempts = 0, updated_at = ?
		WHERE status IN ('pending', 'ready', 'added', 'skipped', 'error')
		AND item_id IN (SELECT id FROM items WHERE session_id = ? AND replaced_at IS NULL)`
	if h == model.Shown {
		q = `UPDATE deliveries SET status = 'pending', error = '', attempts = 0, updated_at = ?
			WHERE status IN ('remove', 'removed')
			AND item_id IN (SELECT id FROM items WHERE session_id = ? AND replaced_at IS NULL)`
		// shown again: its show is yours after all
		if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key IN (
			SELECT 'notmine:show:' || i.tmdb FROM items i WHERE i.session_id = ? AND i.kind = 'episode'
			AND i.tmdb IS NOT NULL AND i.replaced_at IS NULL)
			AND user_id = (SELECT user_id FROM sessions WHERE id = ?)`, id, id); err != nil {
			return fmt.Errorf("store: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, q, ms(now), id); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return tx.Commit()
}

// NotMineShows hides a session and every later episode of its shows: a
// show someone else watches on your TV (identifying one hides it too).
func (s *Store) NotMineShows(ctx context.Context, id int64, now time.Time) ([]int, error) {
	sess, err := s.Session(ctx, id)
	if err != nil {
		return nil, err
	}
	items, err := s.Items(ctx, id)
	if err != nil {
		return nil, err
	}
	var shows []int
	for _, it := range items {
		if it.Kind == model.KindEpisode && it.TMDB != 0 && !slices.Contains(shows, it.TMDB) {
			shows = append(shows, it.TMDB)
			if err := s.SetSetting(ctx, sess.UserID, fmt.Sprintf("notmine:show:%d", it.TMDB), "1"); err != nil {
				return nil, err
			}
		}
	}
	return shows, s.SetHidden(ctx, id, model.Ignored, now)
}

// SettingsWithPrefix returns the user's settings whose key starts with
// prefix, by the rest of the key.
func (s *Store) SettingsWithPrefix(ctx context.Context, userID int64, prefix string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings WHERE user_id = ? AND substr(key, 1, ?) = ?",
		userID, len(prefix), prefix)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[k[len(prefix):]] = v
	}
	return out, rows.Err()
}

// DeleteSetting forgets a user setting.
func (s *Store) DeleteSetting(ctx context.Context, userID int64, key string) error {
	return s.exec(ctx, "DELETE FROM settings WHERE user_id = ? AND key = ?", userID, key)
}

// ErrNoRuntime means a session's titles have no runtime to finish.
var ErrNoRuntime = errors.New("store: no runtime known for this session's titles")

// MarkFinished records that you watched a session to the end: its
// furthest point becomes its titles' whole runtime, so it goes out like
// any finished viewing. For a viewing MiSalaTV saw only part of (the end
// on another device, or a position the app stopped reporting).
func (s *Store) MarkFinished(ctx context.Context, id int64) error {
	var total sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT SUM(runtime_min) FROM items
		WHERE session_id = ? AND replaced_at IS NULL AND runtime_min > 0 AND runtime_estimated = 0`, id).Scan(&total); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if !total.Valid || total.Int64 <= 0 {
		return ErrNoRuntime
	}
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET position_ms = MAX(COALESCE(position_ms, 0), ?) WHERE id = ?`,
		total.Int64*60000, id)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSession
	}
	return nil
}
