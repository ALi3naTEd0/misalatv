package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The settings are replaced whole: a write that fails leaves the old ones,
// nothing is left behind, and a link stays a link.
func TestSettingsWrittenWhole(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles.toml")
	if err := os.WriteFile(real, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	if err := os.Symlink(real, path); err != nil {
		t.Skip("no links here: ", err)
	}
	if err := writeWhole(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(real); string(b) != "new" {
		t.Fatalf("the linked file says %q", b)
	}
	if fi, _ := os.Lstat(path); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	if fi, _ := os.Stat(real); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("others can read it: %v", fi.Mode())
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Fatalf("something was left behind: %v", left)
	}
}
