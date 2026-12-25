package chromium

import (
	"slices"
	"testing"
)

func TestWithScreen(t *testing.T) {
	boot := []string{"HOME=/home/ana", "PATH=/usr/bin"}
	if hasScreen(boot) || hasScreen(withScreen(boot, "HOME=/home/ana\nLANG=es_MX.UTF-8\n")) {
		t.Error("a screen out of nowhere")
	}
	got := withScreen(boot, "HOME=/other\nDISPLAY=:1\nWAYLAND_DISPLAY=wayland-1\n")
	if want := append(slices.Clone(boot), "DISPLAY=:1", "WAYLAND_DISPLAY=wayland-1"); !slices.Equal(got, want) {
		t.Errorf("started before the desktop: %q", got)
	}
	got = withScreen([]string{"DISPLAY=:0", "WAYLAND_DISPLAY=wayland-0", "A=b"}, "DISPLAY=:1\n")
	if want := []string{"A=b", "DISPLAY=:1"}; !slices.Equal(got, want) {
		t.Errorf("a new desktop: %q", got)
	}
	if got := withScreen([]string{"DISPLAY=:0"}, ""); !slices.Equal(got, []string{"DISPLAY=:0"}) {
		t.Errorf("no systemd: %q", got)
	}
}
