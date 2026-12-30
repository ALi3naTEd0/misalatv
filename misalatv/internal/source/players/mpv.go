package players

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// mpv has no way in that is on by default, so a small script of MiSalaTV's,
// in mpv's own folder, writes what plays to a file every three seconds.

//go:embed mpv.lua
var mpvLua string

const scriptName = "misalatv.lua"

// MPVScript is the script, writing to dir.
func MPVScript(dir string) string {
	return strings.Replace(mpvLua, "@DIR@", luaString(dir), 1)
}

func luaString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
}

// mpvDir is mpv's settings folder here.
func mpvDir() string {
	if d := os.Getenv("MPV_HOME"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "mpv")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	d := filepath.Join(base, "mpv")
	if old := filepath.Join(home, ".mpv"); !isDir(d) && isDir(old) {
		return old
	}
	return d
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// HasMPV says whether mpv is on this computer.
func HasMPV() bool {
	if _, err := exec.LookPath("mpv"); err == nil {
		return true
	}
	d := mpvDir()
	return d != "" && isDir(d)
}

// InstallMPV puts the script in mpv's folder. It works from the next time
// mpv opens.
func InstallMPV(stateDir string) error {
	d := mpvDir()
	if d == "" {
		return errors.New("mpv's folder was not found")
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	d = filepath.Join(d, "scripts")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, scriptName), []byte(MPVScript(stateDir)), 0o644)
}

// RemoveMPV takes the script away.
func RemoveMPV() error {
	err := os.Remove(filepath.Join(mpvDir(), "scripts", scriptName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// stale is when a file mpv wrote is no longer now: it closed badly.
const stale = 15 * time.Second

func readMPV(dir string, now time.Time) []Play {
	if dir == "" {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "mpv-*.json"))
	var out []Play
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		if now.Sub(st.ModTime()) > stale {
			if now.Sub(st.ModTime()) > time.Hour {
				_ = os.Remove(f) // left by one that crashed
			}
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct {
			File, Title  string
			Pos, Length  float64
			Paused       bool
			Codec, Gamma string
			Dovi, W, H   float64
			Audio        string
			Channels     float64
		}
		if json.Unmarshal(b, &m) != nil || m.File == "" {
			continue
		}
		p := Play{App: MPV, File: m.File, Title: m.Title, Paused: m.Paused, Pos: seconds(m.Pos), Length: seconds(m.Length),
			Video: &model.Video{Codec: codecName(m.Codec), Width: int(m.W), Height: int(m.H), HDR: "SDR",
				Audio: audioName(m.Audio), AudioChannels: int(m.Channels)}}
		switch {
		case m.Dovi > 0:
			p.Video.HDR = "DV"
		case m.Gamma == "pq":
			p.Video.HDR = "HDR10"
		case m.Gamma == "hlg":
			p.Video.HDR = "HLG"
		}
		out = append(out, p)
	}
	return out
}

func seconds(s float64) time.Duration {
	if math.IsNaN(s) || s < 0 || s > 1e7 {
		return 0
	}
	return time.Duration(s * float64(time.Second))
}

// fileOf is the path of a file:// address; others stay as they are, without
// their query.
func fileOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme == "" || len(u.Scheme) == 1 { // "C:\…"
		return address
	}
	if u.Scheme == "file" {
		return u.Path
	}
	return u.Scheme + "://" + u.Host + u.Path
}

func codecName(c string) string {
	switch strings.ToLower(c) {
	case "hevc", "h265", "hev1", "hvc1":
		return "HEVC"
	case "h264", "avc1":
		return "H.264"
	case "av1", "av01":
		return "AV1"
	case "vp9", "vp09":
		return "VP9"
	}
	return strings.ToUpper(c)
}

func audioName(c string) string {
	switch strings.ToLower(c) {
	case "eac3", "ec-3":
		return "Dolby Digital+"
	case "ac3", "a52", "ac-3":
		return "Dolby Digital"
	case "truehd":
		return "Dolby TrueHD"
	case "dts", "dca":
		return "DTS"
	case "aac", "mp4a":
		return "AAC"
	}
	return strings.ToUpper(c)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
