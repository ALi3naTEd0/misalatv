package androidtv

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

const tubi = "com.tubitv"

// What the box said of Tubi around a break (2026-12-22): Intervention 4x3 on
// from 34:38 at 04:35:11, three ads from 04:37:37 to 04:39:08.
func tubiSays(clock string, up float64, title string, pos, updated int, events ...string) string {
	return clock + "\n" + fmt.Sprintf("%.2f 163599.58", up) + "\n@@\n" +
		"  Sessions Stack - have 5 sessions:\n    ExoPlayerActivitySession com.tubitv/ExoPlayerActivitySession (userId=0)\n      ownerPid=8285, ownerUid=10108, userId=0\n      package=com.tubitv\n      active=true\n" +
		fmt.Sprintf("      state=PlaybackState {state=PLAYING(3), position=%d, buffered position=0, speed=1.0, updated=%d, actions=847, custom actions=[], active item id=200235215, error=null}\n", pos, updated) +
		"      metadata: size=4, description=" + title + ", null, In this follow-up episode, we look at how two people have fared.\n@@\n" +
		"  AudioPlaybackConfiguration piid:1119 deviceId:0 type:android.media.AudioTrack u/pid:10108/8285 state:started attr:AudioAttributes: usage=USAGE_MEDIA content=CONTENT_TYPE_UNKNOWN flags=0xE00\n" +
		"12-22 04:33:47:427 player piid:1095 event:paused\n12-22 04:33:47:500 player piid:1095 event:started\n12-22 04:35:14:524 player piid:1119 event:started\n" +
		strings.Join(events, "\n") + "\n"
}

var tubiBreak = []string{
	"12-22 04:37:37:774 player piid:1119 event:paused", "12-22 04:37:37:826 player piid:1119 event:started",
	"12-22 04:39:08:212 player piid:1119 event:paused", "12-22 04:39:08:289 player piid:1119 event:started",
}

const e3 = "S04:E03 - Follow-Up: Ryan and Hubert"

func TestTubiAdsAreTakenOut(t *testing.T) {
	// up: 121978.57 was 04:40:44.04
	at := func(s string) float64 {
		b, _ := boxClock("12-22 04:40:44:041")
		n, _ := boxClock("12-22 " + s)
		return 121978.57 + (n-b)/1000
	}
	place := func(clock string, events int, length float64, title string) (time.Duration, model.Observation) {
		up := at(clock)
		l, ok := parseAdLook(tubiSays("12-22 "+clock+"884435", up, title, 2078000, 121645306, tubiBreak[:events]...), tubi)
		if !ok {
			t.Fatal("not read")
		}
		s := &posSample{base: 2078000, speed: 1, updated: 121645306, at: up * 1000, length: length, playing: true}
		if length > 0 { // MiSalaTV's app: brought up to now, and held at the length
			s.base, s.updated = math.Min(length, 2078000+s.at-121645306), s.at
		}
		p := time.Duration(s.base+(s.at-s.updated)) * time.Millisecond
		o := model.Observation{State: model.StatePlaying, App: model.App{ID: tubi}, Hint: model.Hint{Title: title}, Position: &p}
		r := &reader{}
		r.takeOutAds(&o, l, s)
		if o.Position == nil || o.PositionUnsure {
			t.Fatalf("%s: %+v", clock, o)
		}
		return *o.Position, o
	}
	for _, length := range []float64{0, 2220_000, 2640_000} { // over ADB; from the app, held or not
		for _, c := range []struct {
			clock  string
			events int
			want   time.Duration
			ad     bool
		}{
			{"04:36:11:000", 0, 35*time.Minute + 38*time.Second, false},
			{"04:37:40:000", 2, 37*time.Minute + 5*time.Second, true},
			{"04:39:00:000", 2, 37*time.Minute + 5*time.Second, true},
			{"04:39:09:000", 4, 37*time.Minute + 5*time.Second, false},
			{"04:40:44:041", 4, 38*time.Minute + 40*time.Second, false},
		} {
			if length == 2220_000 && c.want > 37*time.Minute+10*time.Second {
				continue // past that length: another title's state
			}
			got, o := place(c.clock, c.events, length, e3)
			if (got-c.want).Abs() > 3*time.Second || o.Ad != c.ad {
				t.Errorf("length %v, %s: %v ad %v, want %v ad %v", length, c.clock, got, o.Ad, c.want, c.ad)
			}
		}
	}
}

func TestAdsSince(t *testing.T) {
	m := func(min float64) float64 { return min * 60_000 }
	for name, c := range map[string]struct {
		blips []float64
		to    float64
		want  float64
		ad    bool
	}{
		"none":                          {nil, 30, 0, false},
		"one break":                     {[]float64{10, 12}, 30, 2, false},
		"two":                           {[]float64{10, 12, 20, 21}, 30, 3, false},
		"in the second":                 {[]float64{10, 12, 20}, 21, 3, true},
		"as the state came (a seek)":    {[]float64{0.02, 10, 12}, 30, 2, false},
		"a lone stop is no break":       {[]float64{10}, 30, 0, false},
		"nor does it turn them around":  {[]float64{2, 10, 12, 20, 21}, 30, 3, false},
		"two stops at once are nothing": {[]float64{10, 10.05}, 30, 0, false},
	} {
		var b []float64
		for _, x := range c.blips {
			b = append(b, m(x))
		}
		if got, ad := adsSince(b, 0, m(c.to)); math.Abs(got-m(c.want)) > 1 || ad != c.ad {
			t.Errorf("%s: %v min ad %v, want %v ad %v", name, got/60_000, ad, c.want, c.ad)
		}
	}
}

// Through MiSalaTV's app on the box, with ADB looking for the ads: the next
// episode, played on by itself, starts at 0 and its ads stay out too.
func TestLocalTakesOutTheAdsOfTheNextEpisode(t *testing.T) {
	l := NewLocal(1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan model.Observation, 8)
	go l.Run(ctx, func(o model.Observation) { got <- o })
	b, _ := boxClock("12-22 04:35:11:000")
	look := func(up float64, title string, events ...string) {
		c := time.UnixMilli(int64(b + up*1000 - 121645306)).UTC()
		l.noteAds(tubiSays(c.Format("01-02 15:04:05")+":000000000", up, title, 0, 121645306, events...), tubi)
	}
	next := func(up float64, title string) model.Observation {
		l.Report(Snapshot{Awake: true, UptimeMS: up * 1000, Sessions: []Session{{Package: tubi, State: 3, Speed: 1, Updated: up * 1000,
			Position: math.Min(2600_000, up*1000-121645306), Duration: 2600_000, Title: title, Actions: 847}}})
		return <-got
	}
	const from = 121645.306
	if o := next(from+1, "A"); !o.PositionUnsure {
		t.Error("before ADB looked, its place counts")
	}
	if l.splicedApp() != tubi {
		t.Fatalf("ADB is asked about %q", l.splicedApp())
	}
	var o model.Observation
	for at := 5.0; at <= 2590; at += 5 { // the whole of A, no ads
		look(from+at, "A")
		o = next(from+at, "A")
	}
	if o.PositionUnsure || o.Position == nil || (*o.Position-2590*time.Second).Abs() > 2*time.Second {
		t.Fatalf("A: %+v", o)
	}
	blip := func(at float64) []string {
		c := time.UnixMilli(int64(b + at*1000)).UTC().Format("01-02 15:04:05")
		return []string{c + ":100 player piid:1119 event:paused", c + ":160 player piid:1119 event:started"}
	}
	var ev []string
	for at := 2595.0; at <= 3600; at += 5 { // B from 2595, a break from 3000 to 3120
		if at == 3000 || at == 3120 {
			ev = append(ev, blip(at-1)...)
		}
		if at < 3300 { // then ADB stops answering
			look(from+at, "B", ev...)
		}
		o = next(from+at, "B")
		if want := at >= 3000 && at < 3120; o.Ad != want {
			t.Fatalf("%v: ad %v", at, o.Ad)
		}
	}
	if o.Position == nil || (*o.Position-(3600-2595-120)*time.Second).Abs() > 3*time.Second {
		t.Errorf("B: %v, want 14:45", *o.Position)
	}
}

// Tubi's number for the title comes with its state, or, with MiSalaTV's app
// on the box from before it sent it, from the look ADB takes at the ads.
func TestTubiNumber(t *testing.T) {
	out := tubiSays("12-22 04:40:44:041884435", 121978.57, e3, 2078000, 121645306)
	var o model.Observation
	applySnapshot(Snapshot{Awake: true, Front: tubi, Sessions: parseSessions(strings.Split(out, "@@")[1])}, &o)
	if o.ContentID != 200235215 {
		t.Errorf("over ADB: %d", o.ContentID)
	}
	l, _ := parseAdLook(out, tubi)
	for title, want := range map[string]int64{e3: 200235215, "S04:E04 - Marquel": 0} {
		o := model.Observation{State: model.StatePlaying, App: model.App{ID: tubi}, Hint: model.Hint{Title: title}}
		(&reader{}).takeOutAds(&o, l, nil)
		if o.ContentID != want {
			t.Errorf("%s: %d", title, o.ContentID)
		}
	}
}
