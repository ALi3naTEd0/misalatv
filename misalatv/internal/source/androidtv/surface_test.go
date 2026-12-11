package androidtv

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Hope (2026), 4K HDR10, playing in Plex on the Mi Box (2026-12-10): the
// layers SurfaceCmd lists.
func TestSurfaceVideo(t *testing.T) {
	b, err := os.ReadFile("testdata/surface_plex_hdr10.txt")
	if err != nil {
		t.Fatal(err)
	}
	w, h, hdr, ok := surfaceVideo(string(b), "com.plexapp.android")
	if !ok || w != 3840 || h != 2160 || hdr != "HDR10" {
		t.Errorf("Plex: %dx%d %q %v, want 3840x2160 HDR10", w, h, hdr, ok)
	}
	if _, _, _, ok := surfaceVideo(string(b), "com.netflix.ninja"); ok {
		t.Error("Netflix has no layer on screen")
	}
	sdr := "* Layer 0x1 (SurfaceView[com.google.android.youtube.tv/x.Main](BLAST)#9)\n" +
		"      geomBufferSize=[0 0 1920 1088] geomContentCrop=[0 0 1920 1080] geomCrop=[0 0 -1 -1]\n" +
		"      isOpaque=true dataspace=BT709 (281083904) hdr metadata types=0\n"
	if w, h, hdr, ok := surfaceVideo(sdr, "com.google.android.youtube.tv"); !ok || w != 1920 || h != 1080 || hdr != "" {
		t.Errorf("SDR: %dx%d %q %v", w, h, hdr, ok)
	}
}

// The app on the box sends what it read; the TV's observation carries it.
func TestLocalQualityFromTheApp(t *testing.T) {
	b, _ := os.ReadFile("testdata/surface_plex_hdr10.txt")
	l := NewLocal(1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan model.Observation, 4)
	go l.Run(ctx, func(o model.Observation) { got <- o })
	no := false
	l.Report(Snapshot{Awake: true, UptimeMS: 1000, Dump: &no,
		Sessions: []Session{{Package: "com.plexapp.android", State: 3, Position: 240467, Speed: 1, Updated: 1000, Actions: 970, Title: "Hope"}},
		Shell:    map[string]string{SurfaceCmd: string(b)}})
	select {
	case o := <-got:
		if o.Video == nil || o.Video.Height != 2160 || o.Video.HDR != "HDR10" {
			t.Errorf("video %+v, want 2160 HDR10", o.Video)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no observation")
	}
	if !l.NeedsDump() {
		t.Error("an app without the permission should be granted it")
	}
}

// The app on the box runs the very commands the PC parses.
func TestAppRunsTheSameCommands(t *testing.T) {
	b, err := os.ReadFile("../../../../androidtv/app/src/main/java/tv/misala/app/Quality.kt")
	if err != nil {
		t.Skip("the Android code is not here:", err)
	}
	src := strings.ReplaceAll(string(b), "${'$'}", "$") // Kotlin's $ in a raw string
	cmds := []string{SurfaceCmd, audioCmd, metricsTrim,
		strings.TrimSuffix(videoMetricsCmd, metricsTrim), strings.TrimSuffix(audioMetricsCmd, metricsTrim)}
	cmds = append(cmds, strings.Split(CodecCmd("\x00"), "\x00")...) // Kotlin splices the app in
	for _, cmd := range cmds {
		if !strings.Contains(src, cmd) {
			t.Errorf("Quality.kt does not run %q", cmd)
		}
	}
}
