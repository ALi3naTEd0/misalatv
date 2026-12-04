package api

import (
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestAudioLabel(t *testing.T) {
	for _, c := range []struct {
		codec    string
		ch, kbps int
		want     string
	}{
		{"Dolby Digital+", 0, 0, "Dolby Digital+"},
		{"Dolby Digital+", 6, 640, "Dolby Digital+ 5.1 · 640 kbps"},
		{"AAC", 2, 0, "AAC stereo"},
		{"", 6, 640, ""},
	} {
		if got := AudioLabel(c.codec, c.ch, c.kbps); got != c.want {
			t.Errorf("%v: got %q want %q", c, got, c.want)
		}
	}
	if q := QualityOf(&model.Video{Audio: "DTS"}); q == nil || q.Audio != "DTS" {
		t.Fatalf("audio alone is a quality: %+v", q)
	}
}
