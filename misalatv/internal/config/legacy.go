package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MiSalaTV was called Couchlog until 2026-12-04. What Couchlog left on a
// computer keeps working: its folder is taken over on the first start, paths
// written in the settings that still name it are read from the new one, and
// its COUCHLOG_* variables count as MISALATV_* ones.
const (
	legacyName = "couchlog"
	envPrefix  = "MISALATV_"
	legacyEnv  = "COUCHLOG_"
)

// MigrateLegacy moves Couchlog's folder (settings, database, sign-ins) to
// MiSalaTV's, once: only when the old one exists and the new one does not.
// The database is renamed with it, and on Linux and macOS the old path is
// left as a link to the new one. It reports whether it moved anything.
func MigrateLegacy() (bool, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return false, nil
	}
	return migrateDir(filepath.Join(base, legacyName), filepath.Join(base, "misalatv"))
}

func migrateDir(old, dir string) (bool, error) {
	if fi, err := os.Lstat(old); err != nil || !fi.IsDir() {
		return false, nil // nothing of Couchlog's, or already a link
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return false, nil // MiSalaTV already has its own folder: leave both alone
	}
	if err := os.Rename(old, dir); err != nil {
		return false, err
	}
	// the database and SQLite's two side files move together, or not at all
	db := filepath.Join(dir, legacyName+".db")
	if _, err := os.Stat(db); err == nil {
		for _, ext := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(db+ext, filepath.Join(dir, "misalatv.db"+ext)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return true, err
			}
		}
	}
	_ = os.Symlink(dir, old) // Windows may refuse it; Expand covers that case
	return true, nil
}

// fromLegacy maps a path inside Couchlog's folder to the same file in
// MiSalaTV's, when the old one is gone: settings written by Couchlog name it.
func fromLegacy(p string) string {
	base, err := os.UserConfigDir()
	if err != nil {
		return p
	}
	old := filepath.Join(base, legacyName)
	rest, ok := strings.CutPrefix(p, old+string(filepath.Separator))
	if !ok {
		return p
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if rest == legacyName+".db" {
		rest = "misalatv.db"
	}
	return filepath.Join(base, "misalatv", rest)
}

// envNames adds, after each MISALATV_ name, Couchlog's name for it.
func envNames(names []string) []string {
	out := make([]string, 0, 2*len(names))
	for _, n := range names {
		out = append(out, n)
		if rest, ok := strings.CutPrefix(n, envPrefix); ok {
			out = append(out, legacyEnv+rest)
		}
	}
	return out
}
