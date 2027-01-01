package server

import (
	"context"
	"database/sql"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
)

// importPlex brings in Plex's own history now and every PlexEvery.
func (s *Server) importPlex(ctx context.Context, c *plex.Client, days int) {
	every := s.PlexEvery
	if every <= 0 {
		every = 5 * time.Minute
	}
	for {
		if n, err := s.ImportPlex(ctx, c, days); err != nil {
			s.Log.Warn("Plex import", "err", err)
		} else if n > 0 {
			s.Log.Info("Plex import", "added", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// ImportPlex imports Plex plays since the last one it has (minus two days,
// for plays recorded late), or the last days on the first run.
func (s *Server) ImportPlex(ctx context.Context, c *plex.Client, days int) (int, error) {
	since := time.Now().AddDate(0, 0, -days)
	var last sql.NullInt64
	if err := s.Store.DB().QueryRowContext(ctx, "SELECT MAX(ended_at) FROM sessions WHERE device_id = ?",
		c.DeviceID).Scan(&last); err != nil {
		return 0, err
	}
	if last.Valid {
		if t := time.UnixMilli(last.Int64).Add(-48 * time.Hour); t.After(since) {
			since = t
		}
	}
	plays, err := c.Plays(ctx, since)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, p := range plays {
		// watched on the box: that session is the viewing, the play adds its IDs
		joined := false
		for _, app := range plexApps {
			j, err := s.Store.AttachPlay(ctx, p, app, s.Config.Sinks, time.Now())
			if err != nil {
				return added, err
			}
			if joined = j; joined {
				break
			}
		}
		if joined {
			continue
		}
		ok, err := s.Store.AddPlay(ctx, p, "plex", "Plex", s.Config.Sinks, time.Now())
		if err != nil {
			return added, err
		}
		if ok {
			added++
		}
	}
	return added, nil
}
