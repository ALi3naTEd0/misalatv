// Package store keeps MiSalaTV's history in SQLite: users, devices,
// sessions, items and their deliveries to Trakt and Simkl.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go: cross-compiles without CGO
)

//go:embed schema.sql
var schemaV1 string

//go:embed schema_v2.sql
var schemaV2 string

//go:embed schema_v3.sql
var schemaV3 string

//go:embed schema_v4.sql
var schemaV4 string

//go:embed schema_v5.sql
var schemaV5 string

//go:embed schema_v6.sql
var schemaV6 string

//go:embed schema_v7.sql
var schemaV7 string

//go:embed schema_v8.sql
var schemaV8 string

//go:embed schema_v9.sql
var schemaV9 string

//go:embed schema_v10.sql
var schemaV10 string

// migrations[i] takes the database from version i to i+1.
var migrations = []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5, schemaV6, schemaV7, schemaV8, schemaV9, schemaV10}

// LocalUserID is the single user of a self-hosted install.
const LocalUserID int64 = 1

// TestUserID keeps apart what plays on devices in test mode (someone else's
// TV you are trying out): recorded and identified, but out of your
// history, stats and recommendations, and never sent anywhere.
const TestUserID int64 = 2

// Store is an open MiSalaTV database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and brings its schema
// up to date. It refuses a database written by a newer MiSalaTV.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	// The path goes in a file: URI, so characters that mean something there
	// (% ? #) are escaped; Windows profile folders can contain them.
	esc := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))
	dsn := "file:" + esc + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	// One writer at a time is what SQLite allows anyway; a single connection
	// also keeps the per-connection pragmas in force.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ensureLocalUser(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the handle for packages that build their own queries in this module.
func (s *Store) DB() *sql.DB { return s.db }

// ErrTooNew means the database was created by a newer MiSalaTV.
var ErrTooNew = errors.New("store: this database is from a newer misala.tv; update misala.tv")

// SchemaVersion returns the database's schema version (SQLite user_version).
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

func (s *Store) migrate(ctx context.Context) error {
	v, err := s.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if v > len(migrations) {
		return ErrTooNew
	}
	for ; v < len(migrations); v++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: %w", err)
		}
		if _, err := tx.ExecContext(ctx, migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration to version %d: %w", v+1, err)
		}
		// PRAGMA does not take parameters; v is an int we control.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: %w", err)
		}
	}
	return nil
}

func (s *Store) ensureLocalUser(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO users(id, name, created_at) VALUES (?, 'local', ?), (?, 'test', ?)",
		LocalUserID, ms(time.Now()), TestUserID, ms(time.Now()))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

func ms(t time.Time) int64 { return t.UnixMilli() }
