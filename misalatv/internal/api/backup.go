package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// BackupHooks back up and restore the history; nil Dir = not offered.
type BackupHooks struct {
	// Dir is where the temporary copies are made (next to the database).
	Dir string
	// Restore replaces the history with the checked backup at path, which
	// it then owns (removes or moves).
	Restore func(ctx context.Context, path string) error
}

// maxBackup is the largest backup a restore accepts.
const maxBackup = 512 << 20

// lazyAttach sets the download headers on the first byte, so an error
// before it is still an ordinary error response.
type lazyAttach struct {
	w    http.ResponseWriter
	name string
	sent bool
}

func (l *lazyAttach) Write(p []byte) (int, error) {
	if !l.sent {
		l.sent = true
		h := l.w.Header()
		h.Set("Content-Type", "application/vnd.sqlite3")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, l.name))
		h.Set("Cache-Control", "no-store")
	}
	return l.w.Write(p)
}

// backup downloads the history (the database without sign-ins or the
// tokens of linked apps).
func (a *API) backup(w http.ResponseWriter, r *http.Request) {
	if a.Backup.Dir == "" {
		http.NotFound(w, r)
		return
	}
	out := &lazyAttach{w: w, name: "misalatv-backup-" + a.now().Format("2006-01-02") + ".db"}
	if err := a.Store.Backup(r.Context(), a.Backup.Dir, out); err != nil {
		if !out.sent {
			a.fail(w, err)
		} else if a.Log != nil {
			a.Log.Error("backup", "err", err)
		}
	}
}

// restore replaces the history with an uploaded backup.
func (a *API) restore(w http.ResponseWriter, r *http.Request) {
	if a.Backup.Dir == "" || a.Backup.Restore == nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.CreateTemp(a.Backup.Dir, ".misalatv-restore-*.db")
	if err != nil {
		a.fail(w, err)
		return
	}
	path := f.Name()
	owned := false
	defer func() {
		if !owned {
			os.Remove(path)
			os.Remove(path + "-wal")
			os.Remove(path + "-shm")
		}
	}()
	_, err = io.Copy(f, http.MaxBytesReader(w, r.Body, maxBackup))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "This file is too big to be a misala.tv backup.", http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		badRequest(w, "The file did not arrive whole. Try again.")
		return
	}
	switch err := store.CheckBackup(r.Context(), path); {
	case errors.Is(err, store.ErrTooNew):
		badRequest(w, "This backup is from a newer misala.tv. Update misala.tv first.")
		return
	case err != nil:
		badRequest(w, "This file is not a misala.tv backup.")
		return
	}
	os.Remove(path + "-wal")
	os.Remove(path + "-shm")
	owned = true
	if err := a.Backup.Restore(r.Context(), path); err != nil {
		if errors.Is(err, store.ErrNotBackup) {
			badRequest(w, "This file is not a misala.tv backup.")
			return
		}
		a.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}
