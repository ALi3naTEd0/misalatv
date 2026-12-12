package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestBackupRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var got string
	a := &API{Store: st, Backup: BackupHooks{Dir: dir, Restore: func(_ context.Context, path string) error {
		got = path
		return os.Remove(path)
	}}}
	h := a.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/backup", nil))
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="misalatv-backup-`) {
		t.Fatalf("backup: %d %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}
	file := rec.Body.Bytes()

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/restore", bytes.NewReader(file)))
	if rec.Code != 200 || got == "" {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}

	got = ""
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/restore", strings.NewReader("hello")))
	if rec.Code != http.StatusBadRequest || got != "" {
		t.Errorf("a text file: %d, restored %q", rec.Code, got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".misalatv-*")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}
