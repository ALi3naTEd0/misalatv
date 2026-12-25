package chromium

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

// behindClass names the windows that open behind, for the desktop's rule: a
// sign-in you ask for keeps the browser's own name and opens in front.
const behindClass = "misalatv-background"

// OpenBehind is Open for a window that needs nothing from you: it does not
// take the focus from what you are doing. show brings it to the front, for
// when it does need you. Most desktops already keep a window no one asked
// for from taking the focus; Hyprland gives it to every new one, so there it
// opens in a workspace of its own, out of sight.
func OpenBehind(bin, profileDir, page string) (win *exec.Cmd, show func(), err error) {
	env, err := ScreenEnv()
	if err != nil {
		return nil, nil, err
	}
	show = func() {}
	var args []string
	if envOf(env, "HYPRLAND_INSTANCE_SIGNATURE") != "" && hyprBehind(env) {
		args = append(args, "--class="+behindClass)
		show = func() { hyprShow(env) }
	}
	win, err = open(env, bin, profileDir, page, args...)
	return win, show, err
}

// hyprBehind asks Hyprland to open our windows out of sight: in Lua, or in
// its older settings' own words.
func hyprBehind(env []string) bool {
	return hyprctl(env, "eval", `hl.window_rule({ name = "`+behindClass+`", match = { class = "^`+behindClass+`$" }, workspace = "special:misalatv silent", no_initial_focus = true })`) ||
		hyprctl(env, "keyword", "windowrule", "workspace special:misalatv silent, match:class ^"+behindClass+"$")
}

func hyprShow(env []string) {
	var ws struct {
		Name string `json:"name"`
	}
	out, err := hyprRun(env, "-j", "activeworkspace")
	if err != nil || json.Unmarshal(out, &ws) != nil || ws.Name == "" || strings.ContainsAny(ws.Name, "\"\\\n") {
		return
	}
	const window = "class:^" + behindClass + "$"
	if hyprctl(env, "dispatch", `hl.dsp.window.move({ workspace = "`+ws.Name+`", window = "`+window+`" })`) {
		hyprctl(env, "dispatch", `hl.dsp.focus({ window = "`+window+`" })`)
		return
	}
	hyprctl(env, "dispatch", "movetoworkspace", "name:"+ws.Name+","+window)
}

// hyprctl says whether Hyprland took the order: it answers "ok".
func hyprctl(env []string, args ...string) bool {
	out, err := hyprRun(env, args...)
	return err == nil && strings.TrimSpace(string(out)) == "ok"
}

func hyprRun(env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hyprctl", args...)
	cmd.Env = env
	return cmd.Output()
}

func envOf(env []string, name string) string {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			return v
		}
	}
	return ""
}
