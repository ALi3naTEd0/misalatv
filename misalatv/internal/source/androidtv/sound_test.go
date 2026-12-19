package androidtv

import (
	"fmt"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// What soundCmd prints on a Xiaomi box (Android 14) with HBO Max playing.
func soundOut(id string, uptime float64, sent int64, tracks string) string {
	return fmt.Sprintf(`%.2f
Output thread 0xf4f56dd0, name AudioOut_D, tid 683, type 0 (MIXER):
  Standby: yes
  HAL format: 0x1 (AUDIO_FORMAT_PCM_16_BIT)
  Channel mask: 0x00000003 (front-left, front-right)
  Frames written: 5120
  3 Tracks of which 0 are active
Output thread 0xf0eec640, name AudioOut_%s, tid 25378, type 4 (OFFLOAD):
  Standby: no
  HAL format: 0xa000000 (AUDIO_FORMAT_E_AC3)
  Channel mask: 0x0000003f (front-left, front-right, front-center, low-frequency, back-left, back-right)
  Frames written: %d
  %s
`, uptime, id, sent, tracks)
}

func TestSoundMeter(t *testing.T) {
	const on = "1 Tracks of which 1 are active"
	var m soundMeter
	// the reads of 2026-12-18, 256 kbps
	m.read(soundOut("2D5", 192166.72, 9640960, on), 100)
	if m.channels != 6 || m.kbps != 0 {
		t.Fatalf("first read: %+v, want 6 channels and no bitrate yet", m)
	}
	m.read(soundOut("2D5", 192182.50, 10147840, on), 116)
	if m.kbps != 0 {
		t.Fatalf("one measure is not enough: %+v", m)
	}
	m.read(soundOut("2D5", 192198.36, 10654720, on), 132)
	if m.kbps != 256 {
		t.Fatalf("%+v, want 256 kbps", m)
	}
	m.read(soundOut("2D5", 192214.36, 10800000, on), 148) // paused half of it
	if m.kbps != 256 {
		t.Fatalf("a pause changed it: %+v", m)
	}
	m.read(soundOut("2DD", 192230, 40000, on), 164) // another video
	if m.kbps != 0 || m.channels != 6 {
		t.Fatalf("another video keeps the bitrate of the one before: %+v", m)
	}
	m.read(soundOut("2DD", 192240, 40000, "0 Tracks"), 174)
	if m != (soundMeter{}) {
		t.Fatalf("nothing plays: %+v", m)
	}
}

func TestApplySound(t *testing.T) {
	at := time.Unix(1000, 0)
	obs := func() model.Observation {
		return model.Observation{At: at, State: model.StatePlaying, Video: &model.Video{Audio: "Dolby Digital+"}}
	}
	m := soundMeter{at: 995, channels: 6, kbps: 256}
	r := &reader{audio: "Dolby Digital+", playSince: 900}
	o := obs()
	if r.applySound(&o, m); o.Video.AudioChannels != 6 || o.Video.AudioKbps != 256 {
		t.Fatalf("%+v", o.Video)
	}
	for name, c := range map[string]struct {
		r *reader
		m soundMeter
	}{
		"read before this video started": {&reader{audio: "Dolby Digital+", playSince: 998}, m},
		"an old read":                    {r, soundMeter{at: 905, channels: 6, kbps: 256}},
		"decoded by the box itself":      {&reader{playSince: 900}, m},
	} {
		o := obs()
		if c.r.applySound(&o, c.m); o.Video.AudioChannels != 0 || o.Video.AudioKbps != 0 {
			t.Errorf("%s: %+v", name, o.Video)
		}
	}
}
