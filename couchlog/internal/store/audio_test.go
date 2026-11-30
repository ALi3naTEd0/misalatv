package store

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

func TestSetAudioKeepsWhatALaterReportDoesNotKnow(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	dev, err := s.EnsureDevice(ctx, 1, "plex", "Plex", "")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.StartSession(ctx, dev, model.App{ID: "plex", Name: "Plex"}, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	get := func() *model.Video {
		got, err := s.OpenSession(ctx, dev)
		if err != nil {
			t.Fatal(err)
		}
		return got.Video
	}
	s.SetAudio(ctx, sess.ID, model.Video{Audio: "Dolby Digital+", AudioChannels: 6, AudioKbps: 640})
	s.SetAudio(ctx, sess.ID, model.Video{Audio: "Dolby Digital+"})
	if v := get(); v == nil || v.Audio != "Dolby Digital+" || v.AudioChannels != 6 || v.AudioKbps != 640 {
		t.Fatalf("kept: %+v", v)
	}
	s.SetAudio(ctx, sess.ID, model.Video{Audio: "AAC"})
	if v := get(); v.Audio != "AAC" || v.AudioChannels != 0 || v.AudioKbps != 0 {
		t.Fatalf("another codec does not inherit them: %+v", v)
	}
}
