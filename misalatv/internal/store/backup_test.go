package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func count(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.DB().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := openTemp(t)
	box, err := src.EnsureDevice(ctx, LocalUserID, "androidtv", "Mi Box", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.StartSession(ctx, box, model.App{ID: "com.netflix.ninja", Name: "Netflix"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	src.SetSetting(ctx, LocalUserID, "currency", "MXN")
	src.SetSetting(ctx, LocalUserID, "browser:tokens", `{"old":"Chrome"}`)
	src.SetSetting(ctx, LocalUserID, "cloud:connector", "abc")
	if _, err := src.DB().Exec("INSERT INTO credentials(user_id, service, data, updated_at) VALUES (1, 'trakt', '{\"access\":\"secret\"}', 0)"); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := src.Backup(ctx, dir, &buf); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("secret")) || bytes.Contains(buf.Bytes(), []byte(`"old"`)) {
		t.Fatal("the backup carries a sign-in or an app token")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".misalatv-backup-*")); len(left) > 0 {
		t.Errorf("temporary copy left behind: %v", left)
	}
	file := filepath.Join(dir, "up.db")
	if err := os.WriteFile(file, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckBackup(ctx, file); err != nil {
		t.Fatal(err)
	}

	// A fresh install with its own link, sign-in and a device of its own.
	dst := openTemp(t)
	dst.SetSetting(ctx, LocalUserID, "browser:tokens", `{"new":"Firefox"}`)
	dst.SetSetting(ctx, LocalUserID, "currency", "USD")
	dst.DB().Exec("INSERT INTO credentials(user_id, service, data, updated_at) VALUES (1, 'simkl', '{}', 0)")
	if _, err := dst.EnsureDevice(ctx, LocalUserID, "local", "This TV", "this-tv"); err != nil {
		t.Fatal(err)
	}
	if err := dst.Restore(ctx, file); err != nil {
		t.Fatal(err)
	}
	if n := count(t, dst, "SELECT count(*) FROM sessions"); n != 1 {
		t.Errorf("%d sessions after restore, want 1", n)
	}
	if v, _ := dst.Setting(ctx, LocalUserID, "currency", ""); v != "MXN" {
		t.Errorf("currency %q, want the backup's MXN", v)
	}
	if v, _ := dst.Setting(ctx, LocalUserID, "browser:tokens", ""); v != `{"new":"Firefox"}` {
		t.Errorf("app tokens %q: a restore must keep the ones in use", v)
	}
	if v, _ := dst.Setting(ctx, LocalUserID, "cloud:connector", ""); v != "" {
		t.Errorf("misala.tv link %q came back from the backup", v)
	}
	if n := count(t, dst, "SELECT count(*) FROM credentials WHERE service = 'simkl'"); n != 1 {
		t.Error("the sign-in in use was dropped")
	}
	for _, name := range []string{"Mi Box", "This TV"} {
		if n := count(t, dst, "SELECT count(*) FROM devices WHERE name = ?", name); n != 1 {
			t.Errorf("device %q: %d rows, want 1", name, n)
		}
	}
}

func TestCheckBackupRefusesOtherFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.db")
	os.WriteFile(junk, []byte("not a database at all"), 0o600)
	if err := CheckBackup(ctx, junk); !errors.Is(err, ErrNotBackup) {
		t.Errorf("text file: %v, want ErrNotBackup", err)
	}
}
