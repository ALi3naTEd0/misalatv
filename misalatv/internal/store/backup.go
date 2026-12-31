package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A backup is the database without what lets someone in or acts for you:
// sign-ins (credentials), the tokens of linked apps, browsers and phones,
// the misala.tv link and push tokens. Those stay with the install, so a
// restore never brings them back or replaces the ones in use.
//
// accessWhere picks those in the settings table.
const accessWhere = `key IN ('remote','remote:devices','browser:tokens','tv_apps','install_id','setup_done')
	OR key LIKE 'cloud:%' OR key LIKE 'push:%'`

// ErrNotBackup means the file is not a MiSalaTV database.
var ErrNotBackup = errors.New("store: not a misala.tv backup")

// Backup writes a copy of the database to w, without sign-ins and app
// tokens (see accessWhere). The copy is made in dir and removed after.
func (s *Store) Backup(ctx context.Context, dir string, w io.Writer) error {
	f, err := os.CreateTemp(dir, ".misalatv-backup-*.db")
	if err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	tmp := f.Name()
	f.Close()
	os.Remove(tmp) // VACUUM INTO wants a file that does not exist
	defer os.Remove(tmp)
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	if err := strip(ctx, tmp); err != nil {
		return err
	}
	in, err := os.Open(tmp)
	if err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	defer in.Close()
	_, err = io.Copy(w, in)
	return err
}

// strip removes sign-ins and app tokens from the database at path.
func strip(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		"DELETE FROM credentials",
		"DELETE FROM settings WHERE " + accessWhere,
		"VACUUM", // the deleted pages are not left in the file
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("store: backup: %w", err)
		}
	}
	return nil
}

// CheckBackup opens the file at path as a MiSalaTV database and brings it
// up to this version's schema, so Restore can copy it table by table. It
// changes the file: pass a copy.
func CheckBackup(ctx context.Context, path string) error {
	head := make([]byte, 16)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_, err = io.ReadFull(f, head)
	f.Close()
	if err != nil || string(head) != "SQLite format 3\x00" {
		return ErrNotBackup
	}
	b, err := Open(ctx, path)
	if err != nil {
		if errors.Is(err, ErrTooNew) {
			return err
		}
		return ErrNotBackup
	}
	defer b.Close()
	var n int
	if err := b.db.QueryRowContext(ctx, "SELECT count(*) FROM sessions").Scan(&n); err != nil {
		return ErrNotBackup
	}
	if _, err := b.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("store: restore: %w", err)
	}
	return nil
}

// Restore replaces the history with the one in the backup at path (checked
// with CheckBackup), in one transaction. Sign-ins and app tokens stay as
// they are; devices added since the backup are kept.
func (s *Store) Restore(ctx context.Context, path string) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS up", "file:"+filepath.ToSlash(path)+"?mode=ro"); err != nil {
		return fmt.Errorf("store: restore: %w", err)
	}
	defer conn.ExecContext(context.Background(), "DETACH DATABASE up")
	tables, err := restoreTables(ctx, conn)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	// Devices added here after the backup was made: kept, with their id
	// unless the backup uses it.
	if _, err := tx.ExecContext(ctx, "CREATE TEMP TABLE keep_devices AS SELECT * FROM main.devices"); err != nil {
		return fmt.Errorf("store: restore: %w", err)
	}
	defer conn.ExecContext(context.Background(), "DROP TABLE IF EXISTS temp.keep_devices")
	for _, t := range tables {
		cols, err := columns(ctx, tx, t)
		if err != nil {
			return err
		}
		del := "DELETE FROM main." + t
		if t == "settings" {
			del += " WHERE NOT (" + accessWhere + ")"
		}
		if _, err := tx.ExecContext(ctx, del); err != nil {
			return fmt.Errorf("store: restore %s: %w", t, err)
		}
		ins := "INSERT INTO main." + t + " (" + cols + ") SELECT " + cols + " FROM up." + t
		if t == "settings" {
			ins += " WHERE NOT (" + accessWhere + ")"
		}
		if _, err := tx.ExecContext(ctx, ins); err != nil {
			return fmt.Errorf("store: restore %s: %w", t, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO main.devices (user_id, kind, name, address, created_at)
		SELECT k.user_id, k.kind, k.name, k.address, k.created_at FROM temp.keep_devices k
		WHERE NOT EXISTS (SELECT 1 FROM main.devices d WHERE d.user_id = k.user_id AND d.kind = k.kind AND d.name = k.name)`); err != nil {
		return fmt.Errorf("store: restore devices: %w", err)
	}
	fk, err := tx.QueryContext(ctx, "PRAGMA main.foreign_key_check")
	if err != nil {
		return fmt.Errorf("store: restore: %w", err)
	}
	bad := fk.Next()
	fk.Close()
	if bad {
		return ErrNotBackup
	}
	return tx.Commit()
}

// restoreTables are the tables copied from a backup: all but the users and
// the sign-ins, parents before the tables that point at them.
func restoreTables(ctx context.Context, conn *sql.Conn) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT name FROM main.sqlite_master WHERE type = 'table'
		AND name NOT LIKE 'sqlite_%' AND name NOT IN ('users', 'credentials')
		AND name IN (SELECT name FROM up.sqlite_master WHERE type = 'table')`)
	if err != nil {
		return nil, fmt.Errorf("store: restore: %w", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Foreign keys are checked at commit, so the order only matters for
	// readability: devices and sessions first.
	order := map[string]int{"devices": 0, "sessions": 1, "items": 2}
	rank := func(n string) int {
		if r, ok := order[n]; ok {
			return r
		}
		return 3
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && rank(names[j]) < rank(names[j-1]); j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names, nil
}

// columns lists the columns table t has both here and in the backup,
// quoted, so the copy does not depend on their order.
func columns(ctx context.Context, tx *sql.Tx, t string) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.name FROM pragma_table_info(?, 'main') m
		JOIN pragma_table_info(?, 'up') u ON u.name = m.name`, t, t)
	if err != nil {
		return "", fmt.Errorf("store: restore %s: %w", t, err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return "", err
		}
		cols = append(cols, `"`+strings.ReplaceAll(c, `"`, `""`)+`"`)
	}
	if len(cols) == 0 {
		return "", fmt.Errorf("store: restore %s: no columns", t)
	}
	return strings.Join(cols, ", "), rows.Err()
}
