package server

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/update"
)

// settingAutoUpdate is "off" when MiSalaTV must not update by itself.
const settingAutoUpdate = "auto_update"

// startUpdater looks for newer releases while the server runs.
func (s *Server) startUpdater(ctx context.Context, wg *sync.WaitGroup) {
	if s.Reexec == nil || s.DataDir == "" {
		return
	}
	u := &update.Updater{Version: s.Version, Packaged: s.Packaged, Dir: filepath.Join(s.DataDir, "update"),
		Log: s.Log.With("part", "update"), Restart: s.Reexec, Busy: s.somethingPlays,
		Auto: func(ctx context.Context) bool {
			v, err := s.Store.Setting(ctx, store.LocalUserID, settingAutoUpdate, "")
			return err == nil && v != "off"
		}}
	if !u.Init() {
		return
	}
	u.Clean()
	s.updater = u
	wg.Add(1)
	go func() {
		defer wg.Done()
		u.Run(ctx)
	}()
}

// somethingPlays: a viewing is open (playing or paused), here or on Plex.
func (s *Server) somethingPlays(ctx context.Context) bool {
	for _, user := range []int64{store.LocalUserID, store.TestUserID} {
		if open, err := s.Store.OpenSessions(ctx, user); err != nil || len(open) > 0 {
			return true
		}
	}
	return len(s.PlexSessions(ctx)) > 0
}
