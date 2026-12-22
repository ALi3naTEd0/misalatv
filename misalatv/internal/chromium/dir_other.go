//go:build !windows

package chromium

func realDir(dir string) string { return dir }
