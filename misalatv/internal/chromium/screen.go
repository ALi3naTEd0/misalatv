package chromium

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ErrNoWindow means a window could not open: no desktop to open it on, or
// the browser ended at once.
var ErrNoWindow = errors.New("the window could not open: no desktop session found on the computer with misala.tv")

// screenVars say which desktop a window opens on.
var screenVars = []string{"WAYLAND_DISPLAY", "DISPLAY", "XAUTHORITY", "XDG_SESSION_TYPE", "XDG_CURRENT_DESKTOP", "HYPRLAND_INSTANCE_SIGNATURE"}

// ScreenEnv is the environment for a program with a window. On Linux the
// MiSalaTV service starts with the computer, a second or two before the
// desktop, so it knows no screen and every window it opened closed at once
// until it was restarted (2026-12-25). The desktop tells systemd its screen
// when it starts: it is asked there each time.
func ScreenEnv() ([]string, error) {
	env := os.Environ()
	if runtime.GOOS != "linux" {
		return env, nil
	}
	var said string
	if os.Getenv("INVOCATION_ID") != "" || !hasScreen(env) { // started by systemd, or with no screen
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		b, _ := exec.CommandContext(ctx, "systemctl", "--user", "show-environment").Output()
		said = string(b)
	}
	if env = withScreen(env, said); !hasScreen(env) {
		return nil, ErrNoWindow
	}
	return env, nil
}

func hasScreen(env []string) bool {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); (k == "WAYLAND_DISPLAY" || k == "DISPLAY") && v != "" {
			return true
		}
	}
	return false
}

// withScreen is env with the screen that systemd's show-environment said,
// when it said one: a value left from an earlier desktop goes.
func withScreen(env []string, said string) []string {
	var screen []string
	for _, line := range strings.Split(said, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		for _, name := range screenVars {
			if k == name && v != "" && !strings.HasPrefix(v, "$") { // $'…': a quoted value, none of ours
				screen = append(screen, k+"="+v)
			}
		}
	}
	if !hasScreen(screen) {
		return env
	}
	out := []string{}
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		old := false
		for _, name := range screenVars {
			old = old || k == name
		}
		if !old {
			out = append(out, kv)
		}
	}
	return append(out, screen...)
}
