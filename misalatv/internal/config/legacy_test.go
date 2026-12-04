package config

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestMigrateDir(t *testing.T) {
	base := t.TempDir()
	old, dir := filepath.Join(base, "couchlog"), filepath.Join(base, "misalatv")
	if moved, err := migrateDir(old, dir); moved || err != nil {
		t.Fatalf("nothing to move: %v %v", moved, err)
	}
	os.MkdirAll(filepath.Join(old, "tokens"), 0o700)
	for _, f := range []string{"couchlog.db", "couchlog.db-wal", "config.toml", "tokens/trakt.json"} {
		os.WriteFile(filepath.Join(old, f), []byte(f), 0o600)
	}
	moved, err := migrateDir(old, dir)
	if !moved || err != nil {
		t.Fatalf("moved %v, %v", moved, err)
	}
	for _, f := range []string{"misalatv.db", "misalatv.db-wal", "config.toml", "tokens/trakt.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s not in the new folder: %v", f, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "misalatv.db")); string(b) != "couchlog.db" {
		t.Errorf("database: %q", b)
	}
	if runtime.GOOS != "windows" {
		if b, err := os.ReadFile(filepath.Join(old, "config.toml")); err != nil || string(b) != "config.toml" {
			t.Errorf("old path no longer reaches the settings: %q %v", b, err)
		}
	}
	// a second start finds the link (or nothing) and leaves it alone
	if moved, err := migrateDir(old, dir); moved || err != nil {
		t.Fatalf("moved twice: %v %v", moved, err)
	}
}

func TestMigrateDirKeepsBoth(t *testing.T) {
	base := t.TempDir()
	old, dir := filepath.Join(base, "couchlog"), filepath.Join(base, "misalatv")
	os.MkdirAll(old, 0o700)
	os.MkdirAll(dir, 0o700)
	if moved, _ := migrateDir(old, dir); moved {
		t.Fatal("moved over an existing MiSalaTV folder")
	}
}

func TestEnvNames(t *testing.T) {
	got := envNames([]string{"MISALATV_TMDB_KEY", "TMDB_API_KEY"})
	want := []string{"MISALATV_TMDB_KEY", "COUCHLOG_TMDB_KEY", "TMDB_API_KEY"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestSecretFromCouchlogName(t *testing.T) {
	t.Setenv("COUCHLOG_PLEX_TOKEN", "old")
	if v := (&Config{}).Secret("MISALATV_PLEX_TOKEN"); v != "old" {
		t.Fatalf("got %q", v)
	}
	t.Setenv("MISALATV_PLEX_TOKEN", "new")
	if v := (&Config{}).Secret("MISALATV_PLEX_TOKEN"); v != "new" {
		t.Fatalf("got %q", v)
	}
}
