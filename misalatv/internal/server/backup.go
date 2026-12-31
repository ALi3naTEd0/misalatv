package server

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// PendingRestore is the backup waiting to replace the history, next to the
// database: MiSalaTV stops listening, restores it and starts again.
func PendingRestore(dataDir string) string { return filepath.Join(dataDir, "restore.db") }

// RestoreBackup replaces the history with the checked backup at path. With
// a way to restart, it waits for MiSalaTV to stop (nothing writes while the
// history changes) and the command restores it with ApplyPendingRestore;
// without one (the TV app), it restores now.
func (s *Server) RestoreBackup(ctx context.Context, path string) error {
	if s.Restart == nil {
		defer os.Remove(path)
		if err := s.Store.Restore(ctx, path); err != nil {
			return err
		}
		s.Log.Info("history restored from a backup")
		return nil
	}
	if err := os.Rename(path, PendingRestore(s.DataDir)); err != nil {
		os.Remove(path)
		return err
	}
	s.Log.Info("restoring a backup: misala.tv starts again")
	go func() {
		time.Sleep(300 * time.Millisecond)
		s.Restart()
	}()
	return nil
}

// ApplyPendingRestore restores the backup RestoreBackup left in dataDir,
// if any, and removes it whether or not it worked.
func ApplyPendingRestore(ctx context.Context, st *store.Store, dataDir string, log *slog.Logger) {
	p := PendingRestore(dataDir)
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return
	}
	defer os.Remove(p)
	if err := st.Restore(ctx, p); err != nil {
		log.Error("restore", "err", err)
		return
	}
	log.Info("history restored from a backup")
}
