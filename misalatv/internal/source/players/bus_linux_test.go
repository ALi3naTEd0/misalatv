package players

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestMPRIS(t *testing.T) {
	for name, want := range map[string]string{
		"org.mpris.MediaPlayer2.vlc": "vlc", "org.mpris.MediaPlayer2.vlc.instance77": "vlc", "org.mpris.MediaPlayer2.mpv": "mpv",
		"org.mpris.MediaPlayer2.io.github.celluloid_player.Celluloid": "player.celluloid",
		"org.mpris.MediaPlayer2.firefox.instance_1_23":                "", "org.mpris.MediaPlayer2.spotify": "", "org.mpris.MediaPlayer2.chromium.instance9": "",
	} {
		if a, _ := desktopPlayer(name); a.ID != want {
			t.Errorf("%s → %q, want %q", name, a.ID, want)
		}
	}
	p, ok := fromMPRIS(VLC, map[string]any{"PlaybackStatus": "Paused", "Position": int64(5e6),
		"Metadata": map[string]any{"mpris:length": int64(60e6), "xesam:url": "file:///m/A%20b.mkv"}})
	if !ok || !p.Paused || p.Pos != 5*time.Second || p.Length != time.Minute || p.File != "/m/A b.mkv" {
		t.Fatalf("%+v", p)
	}
	if _, ok := fromMPRIS(VLC, map[string]any{"PlaybackStatus": "Stopped", "Metadata": map[string]any{}}); ok {
		t.Fatal("stopped is nothing")
	}
}

func TestSignature(t *testing.T) {
	for sig, want := range map[string]string{"a{sv}s": "a{sv}", "(s(ii))u": "(s(ii))", "s": "s", "a": "", "(s": ""} {
		if got, _ := first(sig); got != want {
			t.Errorf("%s → %q", sig, got)
		}
	}
	// lengths that lie never read past the message
	for _, b := range [][]byte{{0xff, 0xff, 0xff, 0xff}, {8, 0, 0, 0, 1}, {}} {
		for _, sig := range []string{"s", "as", "a{sv}", "v", "(xs)"} {
			if v, err := (&reader{b: b, o: binary.LittleEndian}).value(sig); err == nil && len(b) != 0 && sig != "v" {
				t.Errorf("%v as %s: %v", b, sig, v)
			}
		}
	}
}
