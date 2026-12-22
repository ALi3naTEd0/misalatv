package androidtv

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

const prime = "com.amazon.amazonvideo.livingroom"

// what the box said while An Honest Liar played (2026-12-22)
const (
	silFront = "    topResumedActivity=ActivityRecord{6b8ab5b u0 com.amazon.amazonvideo.livingroom/com.amazon.ignition.IgnitionActivity t80}\n@@\n"
	silSound = "  AudioPlaybackConfiguration piid:1087 deviceId:16 type:android.media.AudioTrack u/pid:10058/20180 state:started attr:AudioAttributes: usage=USAGE_MEDIA content=CONTENT_TYPE_UNKNOWN flags=0xA00\n" +
		"            176    yes  20180     929     229 A  0x000 00000001 00000003  48000  3   1  0     0     0     0     0  0330B800  16400   16400 A         0        0      false  503.32 t\n@@\n"
	silOther = "  AudioPlaybackConfiguration piid:9 deviceId:16 type:android.media.AudioTrack u/pid:10063/2447 state:started attr:AudioAttributes: usage=USAGE_MEDIA content=CONTENT_TYPE_UNKNOWN flags=0xA00\n@@\n"
	silFilm  = "20180\n@@\n    Pid: 2447\n    Pid: 20180\n        Name: <unknown client>\n        Name: c2.android.aac.decoder\n          non-secure-codec/audio-codec:[]:1\n        Name: c2.amlogic.av1.decoder.secure\n          secure-codec/video-codec:[]:1\n          battery/video-codec:[]:1\n"
	silTease = "20180\n@@\n    Pid: 20180\n        Name: c2.android.aac.decoder\n          non-secure-codec/audio-codec:[]:1\n        Name: c2.amlogic.avc.decoder\n          non-secure-codec/video-codec:[]:1\n    Pid: 2447\n        Name: c2.amlogic.av1.decoder.secure\n          secure-codec/video-codec:[]:1\n"
)

func TestSilentPlayback(t *testing.T) {
	p := parseSilent(silFront+silSound+silFilm, prime, model.StateIdle)
	if p.state != model.StatePlaying || p.codec != "AV1" || p.audio != "AAC" || p.elapsed != 1115*time.Second {
		t.Errorf("the film: %+v", p)
	}
	for name, c := range map[string]struct {
		out  string
		was  model.PlayState
		want model.PlayState
	}{
		"a preview while browsing":      {silFront + silSound + silTease, model.StateIdle, model.StateIdle},
		"another app in front":          {"  topResumedActivity=ActivityRecord{1 u0 com.netflix.ninja/.MainActivity t1}\n@@\n" + silSound + silFilm, model.StatePlaying, model.StateIdle},
		"only another app sounds":       {silFront + silOther + silFilm, model.StateIdle, model.StateIdle},
		"paused after playing":          {silFront + "@@\n" + silFilm, model.StatePlaying, model.StatePaused},
		"still paused":                  {silFront + "@@\n" + silFilm, model.StatePaused, model.StatePaused},
		"a decoder opened, not playing": {silFront + "@@\n" + silFilm, model.StateIdle, model.StateIdle},
		"nothing read":                  {"", model.StatePlaying, model.StateIdle},
	} {
		if p := parseSilent(c.out, prime, c.was); p.state != c.want {
			t.Errorf("%s: %v, want %v", name, p.state, c.want)
		}
	}
}

func TestSilentAppOnlyWhenNoOneElsePlays(t *testing.T) {
	none := Session{Package: prime}
	for name, c := range map[string]struct {
		s    Snapshot
		want string
	}{
		"prime at none":         {Snapshot{Awake: true, Sessions: []Session{none}}, prime},
		"asleep":                {Snapshot{Sessions: []Session{none}}, ""},
		"another app plays":     {Snapshot{Awake: true, Sessions: []Session{none, {Package: "com.netflix.ninja", State: 3}}}, ""},
		"another app in front":  {Snapshot{Awake: true, Front: "com.netflix.ninja", Sessions: []Session{none}}, ""},
		"an app nobody knows":   {Snapshot{Awake: true, Sessions: []Session{{Package: "org.example.x"}}}, ""},
		"prime says it plays":   {Snapshot{Awake: true, Sessions: []Session{{Package: prime, State: 3}}}, ""},
		"prime says it stopped": {Snapshot{Awake: true, Sessions: []Session{{Package: prime, State: 1}}}, ""},
	} {
		if got := silentApp(c.s); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The app on the box reports a session at "none"; ADB, beside it, sees it play.
func TestLocalTakesSilentPlaybackFromADB(t *testing.T) {
	l := NewLocal(1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan model.Observation, 8)
	go l.Run(ctx, func(o model.Observation) { got <- o })
	next := func(s Snapshot) model.Observation {
		t.Helper()
		l.Report(s)
		select {
		case o := <-got:
			return o
		case <-time.After(5 * time.Second):
			t.Fatal("no observation")
			return model.Observation{}
		}
	}
	snap := Snapshot{Awake: true, Sessions: []Session{{Package: prime, Position: 0, Actions: -1}}}
	if o := next(snap); o.State != model.StateIdle {
		t.Fatalf("before ADB looked: %+v", o)
	}
	if l.silentApp() != prime {
		t.Fatalf("ADB is asked about %q", l.silentApp())
	}
	l.noteSilent(silFront+silSound+silFilm, prime, time.Now())
	if o := next(snap); o.State != model.StatePlaying || o.App.ID != prime || o.Position != nil || o.Elapsed == nil || o.Video == nil || o.Video.Codec != "AV1" {
		t.Errorf("playing: %+v", o)
	}
	l.noteSilent(silFront+"@@\n"+silFilm, prime, time.Now())
	if o := next(snap); o.State != model.StatePaused {
		t.Errorf("paused: %+v", o)
	}
	// its session speaks again: it is the one that counts
	snap.Sessions[0].State, snap.Sessions[0].Speed, snap.Sessions[0].Position = 3, 1, 5000
	if o := next(snap); o.State != model.StatePlaying || o.Position == nil {
		t.Errorf("its own session: %+v", o)
	}
	if l.silentApp() != "" {
		t.Error("ADB is still asked while the app says it plays")
	}
	// an old look does not stand for now
	snap.Sessions[0] = Session{Package: prime, Actions: -1}
	l.noteSilent(silFront+silSound+silFilm, prime, time.Now().Add(-time.Minute))
	if o := next(snap); o.State != model.StateIdle {
		t.Errorf("a minute-old look: %+v", o)
	}
}

// The driver logs the picture's size once, when the video starts. Noticed
// 18 minutes later, that line is still this video's (1080p, 2026-12-22).
func TestSilentPlaybackKeepsThePictureLoggedWhenItBegan(t *testing.T) {
	for _, before := range []int{0, 1} { // MiSalaTV just started, or already looking
		l := NewLocal(1)
		ctx, cancel := context.WithCancel(context.Background())
		got := make(chan model.Observation, 8)
		go l.Run(ctx, func(o model.Observation) { got <- o })
		next := func(s Snapshot) model.Observation { l.Report(s); return <-got }
		began := float64(time.Now().Add(-1115 * time.Second).Unix())
		if before == 1 {
			next(Snapshot{Awake: true})
		} else {
			began -= 600 // it was also paused for 10 minutes
		}
		l.noteKernel(kernelPic{width: 1920, height: 1080, resAt: began})
		snap := Snapshot{Awake: true, Sessions: []Session{{Package: prime, Actions: -1}}}
		next(snap)
		l.noteSilent(silFront+silSound+silFilm, prime, time.Now())
		if o := next(snap); o.Video == nil || o.Video.Width != 1920 || o.Video.Codec != "AV1" {
			t.Errorf("case %d: %+v", before, o.Video)
		}
		// a size from the video before stays out
		if before == 1 {
			l.noteKernel(kernelPic{width: 3840, height: 2160, resAt: began - 60})
			if o := next(snap); o.Video != nil && o.Video.Width != 0 {
				t.Errorf("the video before: %+v", o.Video)
			}
		}
		cancel()
	}
}

// The break of five ads in An Honest Liar, as the box logged it (2026-12-22).
const silAds = `         1797934090.029 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934090.137 20180  6477 W SCRIPT  : [SCRIPT:MegablastLog] [SosClient#updateSOSUrlFromPauseBehavior] fallback to : https://example.com
         1797934090.169 20180  6477 W SCRIPT  : [SCRIPT:MegablastLog] [SosClient#updateSOSUrlFromPauseBehavior] fallback to : https://example.com
         1797934141.394 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934141.899 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934174.138 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934190.174 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934206.172 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934238.380 20180  7332 W MML     : [MML:MPBInstance] _av_mpb_v3_instance_get_property(playbackSpeed): property not recognized
         1797934238.744 20180  6477 W SCRIPT  : [SCRIPT:MegablastLog] [SosClient#updateSOSUrlFromPauseBehavior] fallback to : https://example.com
`

func TestSilentPlaybackTellsItsAds(t *testing.T) {
	lines := strings.SplitAfter(silAds, "\n")
	at := func(now, n int) string { // the first n lines, at that time
		return silFront + strings.TrimSuffix(silSound, "@@\n") + fmt.Sprintf("adnow %d\n", now) + strings.Join(lines[:n], "") + "@@\n" + silFilm
	}
	idle := silentPlay{state: model.StateIdle}
	look := func(out string, was silentPlay) (silentPlay, model.Observation) {
		p := parseSilent(out, prime, was.state)
		p.addAds(out, was)
		o := model.Observation{State: model.StateIdle}
		p.apply(&o)
		return p, o
	}
	for name, c := range map[string]struct {
		now, n int
		ad     bool
		time   time.Duration
	}{
		"the film before":           {1797934080, 0, false, 0},
		"in the first ad":           {1797934100, 3, true, 10 * time.Second},
		"in the last ad":            {1797934230, 8, true, 140 * time.Second},
		"the film again":            {1797934300, 10, false, 148 * time.Second},
		"its end was not logged":    {1797934500, 8, false, 116 * time.Second},
		"a lone edge, long ago":     {1797934500, 3, false, 0},
		"a break before this track": {1797936000, 10, false, 0},
	} {
		if _, o := look(at(c.now, c.n), idle); o.Ad != c.ad || (o.AdTime-c.time).Abs() > time.Second {
			t.Errorf("%s: ad %v, %v of ads; want %v, %v", name, o.Ad, o.AdTime, c.ad, c.time)
		}
	}
	// the box forgets its log: a break seen stays, once
	p, _ := look(at(1797934230, 8), idle)
	p, _ = look(at(1797934300, 10), p)
	p, o := look(at(1797934900, 0), p)
	if o.Ad || (o.AdTime-148*time.Second).Abs() > time.Second {
		t.Errorf("after the log went: %v of ads, in one %v", o.AdTime, o.Ad)
	}
	// or forgets it bit by bit, its beginning first
	q, _ := look(at(1797934300, 10), idle)
	for n := 3; n <= 8; n++ {
		out := strings.Replace(at(1797934310+n, 10), strings.Join(lines[:n], ""), "", 1)
		if q, o = look(out, q); o.Ad || (o.AdTime-148*time.Second).Abs() > time.Second {
			t.Errorf("without its first %d lines: ad %v, %v of ads", n, o.Ad, o.AdTime)
		}
	}
	// noticed with its beginning gone: what is left of it counts
	if _, o = look(strings.Replace(at(1797934300, 10), strings.Join(lines[:3], ""), "", 1), idle); o.Ad || (o.AdTime-97*time.Second).Abs() > time.Second {
		t.Errorf("first seen without its beginning: ad %v, %v of ads", o.Ad, o.AdTime)
	}
	// a pause keeps it; a new track starts from none
	paused := silFront + "@@\n" + silFilm
	if p, _ = look(paused, p); len(p.ads) != 1 {
		t.Errorf("paused: %+v", p.ads)
	}
	p.elapsed = 2000 * time.Second
	if _, o = look(at(1797934900, 0), p); o.AdTime != 0 {
		t.Errorf("a new track: %v of ads", o.AdTime)
	}
}
