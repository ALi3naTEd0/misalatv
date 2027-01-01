package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source"
)

// AddPlay records a viewing a source already recorded and identified (Plex):
// a closed session with its item and a pending delivery per sink. A play
// seen before (same SourceKey) is skipped. It reports whether it was new.
// A play without any external ID is kept unidentified, for the picker.
func (s *Store) AddPlay(ctx context.Context, p source.Play, appID, appName string, sinks []string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	defer tx.Rollback()
	var userID int64
	if err := tx.QueryRowContext(ctx, "SELECT user_id FROM devices WHERE id = ?", p.DeviceID).Scan(&userID); err != nil {
		return false, fmt.Errorf("store: device %d: %w", p.DeviceID, err)
	}
	played := p.EndedAt.Sub(p.StartedAt)
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO sessions(user_id, device_id, source_key, app_id, app_name,
		started_at, last_seen_at, last_play_at, ended_at, played_ms, state, hint_title, hint_season, hint_episode)
		VALUES (?,?,?,?,?,?,?,?,?,?, 'closed', ?,?,?)`,
		userID, p.DeviceID, p.SourceKey, appID, appName, ms(p.StartedAt), ms(p.EndedAt), ms(p.EndedAt), ms(p.EndedAt),
		played.Milliseconds(), p.Identity.Title, nullInt(p.Identity.Season), nullInt(p.Identity.Episode))
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	id := p.Identity
	known := id.Title != "" && (id.TMDB != 0 || id.IMDb != "" || id.TVDB != 0)
	n, _ := res.RowsAffected()
	sid, _ := res.LastInsertId()
	if n == 0 {
		// Here already. If its IDs could not be read that time (plex.tv did
		// not answer) and nobody touched it since, it takes them now.
		if !known {
			return false, nil
		}
		err := tx.QueryRowContext(ctx, `SELECT id FROM sessions WHERE user_id = ? AND source_key = ? AND hidden = ''
			AND NOT EXISTS (SELECT 1 FROM items WHERE session_id = sessions.id)`, userID, p.SourceKey).Scan(&sid)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("store: %w", err)
		}
	}
	if known {
		if err := identifyTx(ctx, tx, sid, modelItem(p), sinks, now); err != nil {
			return false, err
		}
	}
	return n > 0, tx.Commit()
}

func modelItem(p source.Play) []model.Item {
	return []model.Item{{Identity: p.Identity, Poster: p.Poster}}
}

// AttachPlay joins a play a source recorded (Plex's history) to the session
// a device already recorded of it (Plex on the box), instead of adding a
// second session: the box's session started before the play was marked
// watched and was still going within 15 minutes of it. The session takes
// the play's key, so later imports skip the play, and its exact IDs when
// the session has another title or none (unless you hid it as not yours).
// It reports whether a session was found.
func (s *Store) AttachPlay(ctx context.Context, p source.Play, appID string, sinks []string, now time.Time) (bool, error) {
	var id int64
	var hidden string
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM sessions WHERE source_key = ?", p.SourceKey).Scan(&id); err == nil {
		return true, nil // joined (or added) before
	} else if err != sql.ErrNoRows {
		return false, fmt.Errorf("store: %w", err)
	}
	err := s.db.QueryRowContext(ctx, `SELECT id, hidden FROM sessions
		WHERE app_id = ? AND user_id = (SELECT user_id FROM devices WHERE id = ?) AND source_key LIKE 'live:%'
		  AND hidden != 'short' AND started_at <= ? AND COALESCE(ended_at, last_seen_at) >= ?
		ORDER BY ABS(COALESCE(ended_at, last_seen_at) - ?) LIMIT 1`,
		appID, p.DeviceID, ms(p.EndedAt.Add(10*time.Minute)), ms(p.EndedAt.Add(-15*time.Minute)), ms(p.EndedAt)).Scan(&id, &hidden)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE sessions SET source_key = ? WHERE id = ?", p.SourceKey, id); err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	pid := p.Identity
	if model.Hidden(hidden) == model.Ignored || pid.Title == "" || (pid.TMDB == 0 && pid.IMDb == "" && pid.TVDB == 0) {
		return true, nil
	}
	its, err := s.Items(ctx, id)
	if err != nil {
		return true, err
	}
	if len(its) == 1 && its[0].Identity.SameTitle(pid) && !its[0].Guessed {
		return true, nil
	}
	return true, s.Identify(ctx, id, modelItem(p), sinks, now)
}
