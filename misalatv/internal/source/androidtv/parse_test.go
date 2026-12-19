package androidtv

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// A box playing Netflix, with YouTube paused in the background: shaped
// like `dumpsys media_session` on Android TV 9.
const mediaSessions = `MEDIA SESSION SERVICE (dumpsys media_session)
  Sessions Stack - have 2 sessions:
    YouTube com.google.android.youtube.tv/YouTube (userId=0)
      ownerPid=2211, ownerUid=10061, userId=0
      package=com.google.android.youtube.tv
      active=true
      state=PlaybackState {state=2, position=50000, buffered position=0, speed=0.0, updated=4000000, actions=0, custom actions=[], active item id=-1, error=null}
      metadata:size=3, description=Some video, Some channel, null
    Netflix com.netflix.ninja/Netflix (userId=0)
      ownerPid=1234, ownerUid=10050, userId=0
      package=com.netflix.ninja
      active=true
      state=PlaybackState {state=3, position=1200000, buffered position=0, speed=1.0, updated=5000000, actions=1590, custom actions=[], active item id=-1, error=null}
      metadata:size=5, description=Ozark, Season 1: Episode 2, null
`

func stateOut(wake, resumed, uptime, sessions string) string {
	return wake + "\n@@\n" + resumed + "\n@@\n" + uptime + "\n@@\n" + sessions
}

const awake = "  mWakefulness=Awake"

func TestParseStatePlaying(t *testing.T) {
	var o model.Observation
	// uptime 5010 s: 10 s after Netflix sampled its position
	parseState(stateOut(awake, "    mResumedActivity: ActivityRecord{abc u0 com.netflix.ninja/.MainActivity t12}", "5010.00 9000.00", mediaSessions), &o)
	if o.State != model.StatePlaying || o.App.ID != "com.netflix.ninja" || o.App.Name != "Netflix" {
		t.Fatalf("observation %+v", o)
	}
	if o.Hint.Title != "Ozark" || o.Hint.Subtitle != "Season 1: Episode 2" || o.MediaID != "Ozark" {
		t.Errorf("hint %+v media %q", o.Hint, o.MediaID)
	}
	if o.Position == nil || *o.Position != 1210*time.Second {
		t.Errorf("position %v, want 1210 s (advanced to now)", o.Position)
	}
}

func TestParseStatePausedDoesNotAdvance(t *testing.T) {
	var o model.Observation
	parseState(stateOut(awake, " mResumedActivity: ActivityRecord{x u0 com.google.android.youtube.tv/.Main t3}", "5010.0 1", mediaSessions), &o)
	if o.State != model.StatePaused || o.Position == nil || *o.Position != 50*time.Second || o.Hint.Subtitle != "Some channel" {
		t.Errorf("observation %+v pos %v", o, o.Position)
	}
}

func TestParseStateOffAndSystem(t *testing.T) {
	var o model.Observation
	parseState(stateOut("  mWakefulness=Asleep", "", "1 1", ""), &o)
	if o.State != model.StateOff {
		t.Errorf("asleep: %+v", o)
	}
	o = model.Observation{}
	parseState(stateOut(awake, " mResumedActivity: ActivityRecord{x u0 com.google.android.tvlauncher/.Main t1}", "1 1", mediaSessions), &o)
	if o.State != model.StateIdle || o.App.ID != "" {
		t.Errorf("launcher: %+v", o)
	}
	// An unknown app with no media session is not a player.
	o = model.Observation{}
	parseState(stateOut(awake, " mResumedActivity: ActivityRecord{x u0 com.example.weather/.Main t1}", "1 1", mediaSessions), &o)
	if o.App.ID != "" {
		t.Errorf("unknown app reported: %+v", o)
	}
	// A known app open in its menu, no session: idle in that app.
	o = model.Observation{}
	parseState(stateOut(awake, " mResumedActivity: ActivityRecord{x u0 com.disney.disneyplus/.Main t1}", "1 1", mediaSessions), &o)
	if o.State != model.StateIdle || o.App.Name != "Disney+" || o.MediaID != "" {
		t.Errorf("app menu: %+v", o)
	}
}

func TestParseStateUnknownPlayer(t *testing.T) {
	s := strings.ReplaceAll(mediaSessions, "com.netflix.ninja", "org.some.player")
	var o model.Observation
	parseState(stateOut(awake, " mResumedActivity: ActivityRecord{x u0 org.some.player/.Main t1}", "5000 1", s), &o)
	if o.App.Name != "Player" || o.State != model.StatePlaying {
		t.Errorf("unknown player: %+v", o)
	}
}

func TestParseDecoders(t *testing.T) {
	out := `   12: { (com.netflix.ninja, 1234, 10050) android.media.mediacodec.codec=c2.amlogic.hevc.decoder,android.media.mediacodec.mime=video/hevc,android.media.mediacodec.width=3840,android.media.mediacodec.height=2160,android.media.mediacodec.encoder=0 }
   13: { (com.example.cam, 1, 1) android.media.mediacodec.mime=video/avc,android.media.mediacodec.width=1280,android.media.mediacodec.height=720,android.media.mediacodec.encoder=1 }`
	seen := map[string]bool{}
	if got := parseDecoders(out, seen, true); len(got) != 0 {
		t.Errorf("first read reported %+v; it should only mark", got)
	}
	out += "\n   14: { (com.wbd.stream, 9, 9) android.media.mediacodec.mime=video/av01,android.media.mediacodec.width=1920,android.media.mediacodec.height=1080 }"
	got := parseDecoders(out, seen, false)
	if len(got) != 1 || got[0].app != "com.wbd.stream" || got[0].codec != "AV1" || got[0].width != 1920 || got[0].height != 1080 {
		t.Errorf("decoders %+v", got)
	}
}

func TestParseHDR(t *testing.T) {
	out := `1764100000.123 kernel: [  10.1] DV: [1, 2, 10, HDR10, 0]
1764100500.500 kernel: [  20.2] DV: [1, 2, 8, sdr, 0]`
	evs, last := parseHDR(out, 0)
	if len(evs) != 2 || evs[1].format != "SDR" || last != 1764100500.5 {
		t.Fatalf("events %+v last %v", evs, last)
	}
	if evs, _ := parseHDR(out, last); len(evs) != 0 {
		t.Errorf("old events reported again: %+v", evs)
	}
}

// Netflix on the Mi Box (Android 14, 2026-12-11): the protected plane is
// invisible to SurfaceFlinger, and the kernel log is the picture.
func TestParseKernelAndroid14(t *testing.T) {
	out := `         1796974696.631     0     0 D [2 T22984 ..] [amlcom]: hevc video changed to 3840 x 2160 60 fps clk->800MHZ
         1796974698.126     0     0 I [0 T241   ..] [amlv4l]: [279]: Parse from ucode, visible(3840 x 2160), coded(3840 x 2176), scan:P, bitdepth(10), DW/TW(3, 0)
         1796974613.357     0     0 I [0 T1473  dh] [hdmitx: ] hdmitx_set_drm_pkt: tf=1, cf=1, colormetry=0
         1796974698.326     0     0 I [0 T14    dh] [hdmitx: ] hdmitx_set_drm_pkt: tf=16, cf=9, colormetry=0`
	p, ok := parseKernel(out)
	if !ok || p.width != 3840 || p.height != 2160 || p.hdr != "HDR10" {
		t.Fatalf("kernel %+v ok=%v, want 3840x2160 HDR10", p, ok)
	}
	o := model.Observation{State: model.StatePlaying, Video: &model.Video{Width: 1920, Height: 1080}}
	applyKernel(&o, p)
	if o.Video.Width != 3840 || o.Video.HDR != "HDR10" {
		t.Errorf("applied %+v, want the kernel picture over the overlay", o.Video)
	}
}

// Android 14 drops the DV line; the HDMI packet's transfer function says it.
func TestParseHDRAndroid14(t *testing.T) {
	out := `                 1796794285.225     0     0 I [0 T61    dh] [hdmitx: ] hdmitx_set_drm_pkt: tf=16, cf=9, colormetry=0
                 1796794285.225     0     0 I [0 T61    dh] [hdmitx: ] SDR->HDR enter mute
                 1796794370.743     0     0 I [0 T17191 dh] [hdmitx: ] hdmitx_set_drm_pkt: tf=1, cf=1, colormetry=0
                 1796794370.743     0     0 I [0 T17191 dh] [hdmitx: ] hdmitx_set_drm_pkt: HDR->SDR, DRM_DB[0]=2
                 1796794561.083     0     0 I [0 T240   dh] [hdmitx: ] hdmitx_set_drm_pkt: tf=18, cf=9, colormetry=0`
	evs, last := parseHDR(out, 0)
	if len(evs) != 3 || evs[0].format != "HDR10" || evs[1].format != "SDR" || evs[2].format != "HLG" || last != 1796794561.083 {
		t.Fatalf("events %+v last %v", evs, last)
	}
	// With a DV line there (up to Android 11), the HDMI packets are ignored.
	evs, _ = parseHDR("1764100000.123 kernel: [  10.1] DV: [1, 2, 8, sdr, 0]\n1764100001.0 x hdmitx_set_drm_pkt: tf=16, cf=9", 0)
	if len(evs) != 1 || evs[0].format != "SDR" {
		t.Errorf("DV case %+v", evs)
	}
}

// YouTube stamps its position with a clock that skips the box's sleep:
// "0:00 at updated" read as 76 min into a film five minutes in.
func TestRebaseYouTubeClockSkew(t *testing.T) {
	const skew = 4_281_000 // the box slept ~71 min
	yt := func(state, pos, updated int) string {
		return `MEDIA SESSION SERVICE (dumpsys media_session)
  Sessions Stack - have 1 sessions:
    YouTube com.google.android.youtube.tv/YouTube (userId=0)
      package=com.google.android.youtube.tv
      active=true
      state=PlaybackState {state=` + strconv.Itoa(state) + `, position=` + strconv.Itoa(pos) + `, buffered position=0, speed=1.0, updated=` + strconv.Itoa(updated) + `, actions=382, custom actions=[], active item id=-1, error=null}
      metadata: size=5, description=Meet Me Where I Am, Películas y TV de YouTube, null
`
	}
	const front = " mResumedActivity: ActivityRecord{x u0 com.google.android.youtube.tv/.Main t3}"
	r := &reader{}
	read := func(uptimeMS, state, pos, updated int) time.Duration {
		var o model.Observation
		r.rebase(&o, parseState(stateOut(awake, front, strconv.FormatFloat(float64(uptimeMS)/1000, 'f', 3, 64)+" 1", yt(state, pos, updated)), &o))
		if o.Position == nil {
			t.Fatal("no position")
		}
		return *o.Position
	}
	// After a restart, mid-video: nothing to learn from yet, and a stamp
	// that old may be skewed: shown, but unsure.
	var o model.Observation
	r.rebase(&o, parseState(stateOut(awake, front, "80000.000 1", yt(3, 600_000, 80_000_000-skew-60_000)), &o))
	if !o.PositionUnsure {
		t.Fatal("old stamp after a restart not marked unsure")
	}
	// A new video starts at uptime 82,018 s, stamped 71 min behind.
	start := 82_018_000
	o = model.Observation{}
	r.rebase(&o, parseState(stateOut(awake, front, "82021.000 1", yt(3, 476, start-skew)), &o))
	if o.PositionUnsure {
		t.Fatal("still unsure after the stamp changed")
	}
	if got := read(start+3_000, 3, 476, start-skew); got > 5*time.Second {
		t.Fatalf("at the start: %v, want ~3s", got)
	}
	if got := read(start+300_000, 3, 476, start-skew); got < 295*time.Second || got > 302*time.Second { // off by the polling delay at most
		t.Fatalf("5 min in: %v, want ~5m", got)
	}
	// Paused and played again at 4:04: still right.
	read(start+310_000, 2, 244_663, start+305_000-skew)
	if got := read(start+400_000, 3, 244_663, start+395_000-skew); got < 240*time.Second || got > 250*time.Second {
		t.Fatalf("after play: %v, want ~4m09s", got)
	}
}

// An app on the right clock is left alone, even with a slow first read.
func TestRebaseRightClock(t *testing.T) {
	r := &reader{}
	o := model.Observation{App: model.App{ID: "com.netflix.ninja"}}
	r.rebase(&o, &posSample{base: 1000, speed: 1, updated: 5_000_000, at: 5_010_000, playing: true})
	r.rebase(&o, &posSample{base: 2000, speed: 1, updated: 5_020_000, at: 5_022_000, playing: true})
	if o.Position != nil {
		t.Fatalf("rebased: %v", *o.Position)
	}
	// A first read with a fresh stamp is sure: a skew could not hide in it.
	if o.PositionUnsure {
		t.Fatal("fresh stamp marked unsure")
	}
}

func TestAppNameIsNoTitle(t *testing.T) {
	if !isAppName("PrimeVideo") || !isAppName("Prime Video") || isAppName("Reacher") || isAppName("") {
		t.Fatal("isAppName")
	}
}

// Tubi autoplays the next episode publishing the new title only: the old
// state's clock must not run on into it (Intervention 3x8 → 3x9 read 58 min).
func TestTitleChangeOnTheSameStamp(t *testing.T) {
	r := &reader{}
	read := func(title string, at, base, updated float64) time.Duration {
		o := model.Observation{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: title}}
		p := time.Duration(base+(at-updated)) * time.Millisecond
		o.Position = &p
		r.rebase(&o, &posSample{base: base, speed: 1, updated: updated, at: at, playing: true})
		return *o.Position
	}
	const t0 = 1_000_000
	if got := read("S03:E08 - Laney", t0+5_000, 306_000, t0); got != 311*time.Second {
		t.Fatalf("E08: %v", got)
	}
	read("S03:E08 - Laney", t0+2_500_000, 306_000, t0)
	// the title changes, the state does not
	if got := read("S03:E09 - Ashley", t0+2_505_000, 306_000, t0); got != 0 {
		t.Fatalf("E09 at its start: %v, want 0", got)
	}
	if got := read("S03:E09 - Ashley", t0+2_925_000, 306_000, t0); got != 420*time.Second {
		t.Fatalf("E09 seven minutes in: %v", got)
	}
	// Tubi publishes again (a pause, a seek): its position is the title's own.
	if got := read("S03:E09 - Ashley", t0+2_930_000, 425_000, t0+2_929_000); got != 426*time.Second {
		t.Fatalf("after a new state: %v", got)
	}
}

// The same through MiSalaTV's app on the box: Android gives it the position
// brought up to now, with a new stamp, stopped at the title's length
// (Intervention 3x15 sat at 100 %, 2026-12-14).
func TestTitleChangeThroughTheApp(t *testing.T) {
	const t0, e14 = 323_791_709.0, 2_592_000.0
	for _, next := range []float64{2_653_000, 2_400_000} { // longer and shorter than the one before
		for _, sendsLength := range []bool{true, false} {
			if !sendsLength && next < e14 {
				continue // only the length tells a shorter title's end from a place to resume at
			}
			r := &reader{}
			read := func(title string, at, pos, length float64) *time.Duration {
				lag := float64(int(at/5_000) % 7) // ms between the stamp and the read (2653002, 2653007, …)
				p := time.Duration(math.Min(pos, length)+lag) * time.Millisecond
				o := model.Observation{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: title}, Position: &p}
				s := &posSample{base: math.Min(pos, length), speed: 1, updated: at - lag, at: at, playing: true}
				if sendsLength {
					s.length = length
				}
				r.rebase(&o, s)
				return o.Position
			}
			at := t0
			for ; at < t0+787_000; at += 5_000 { // the last 14 s are past its length
				if p := read("S03:E14 - Pam", at, 1_819_000+at-t0, e14); p == nil || *p > 2593*time.Second {
					t.Fatalf("E14: %v", p)
				}
			}
			start := at
			for ; at < start+600_000; at += 5_000 {
				want := time.Duration(at-start) * time.Millisecond
				if p := read("S03:E15 - Jill", at, 1_819_000+at-t0, next); p == nil || *p != want {
					t.Fatalf("E15 (length %v, sent %v): %v, want %v", next, sendsLength, p, want)
				}
			}
			// paused and played: Tubi publishes the episode's own place
			if p := read("S03:E15 - Jill", at, 580_000, next); p == nil || p.Truncate(time.Second) != 580*time.Second {
				t.Fatalf("after a new state: %v", p)
			}
			if p := read("S03:E15 - Jill", at+5_000, 585_000, next); p == nil || p.Truncate(time.Second) != 585*time.Second {
				t.Fatalf("after a new state, later: %v", p)
			}
		}
	}
}

// Another title picked by hand keeps the place it resumes at.
func TestTitleChangeWithItsOwnPlace(t *testing.T) {
	r := &reader{}
	read := func(title string, at, pos float64) time.Duration {
		p := time.Duration(pos) * time.Millisecond
		o := model.Observation{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: title}, Position: &p}
		r.rebase(&o, &posSample{base: pos, speed: 1, updated: at, at: at, length: 3_000_000, playing: true})
		return *o.Position
	}
	read("A", 100_000, 1_000_000)
	read("A", 105_000, 1_005_000)
	for i, pos := range []float64{600_000, 605_000, 610_000} {
		if got := read("B", 110_000+float64(i)*5_000, pos); got != time.Duration(pos)*time.Millisecond {
			t.Fatalf("B at %v: %v", pos, got)
		}
	}
	// B paused half an hour, then C picked, further on than B was
	p := 610 * time.Second
	o := model.Observation{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: "B"}, Position: &p}
	r.rebase(&o, &posSample{base: 610_000, speed: 1, updated: 121_000, at: 121_000})
	if got := read("C", 1_921_000, 900_000); got != 900*time.Second {
		t.Fatalf("C after a pause: %v", got)
	}
}

// MiSalaTV starts while the position is already held at the title's length:
// it says nothing until the app publishes a place.
func TestStartedAtTheHeldEnd(t *testing.T) {
	r := &reader{}
	read := func(at, pos float64) *time.Duration {
		p := time.Duration(pos) * time.Millisecond
		o := model.Observation{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: "E15"}, Position: &p}
		r.rebase(&o, &posSample{base: pos, speed: 1, updated: at, at: at, length: 2_653_000, playing: true})
		return o.Position
	}
	if read(100_000, 2_653_000) != nil || read(105_000, 2_653_000) != nil {
		t.Fatal("a held end taken as the place")
	}
	if p := read(110_000, 700_000); p == nil || *p != 700*time.Second {
		t.Fatalf("after a new state: %v", p)
	}
}

// The range the driver logged belongs to the video that started then: not to
// the next app, nor to an app with no video on record (an 11-minute Prime
// session with no picture size read HDR10 left over from the episode before).
func TestHDRStaysWithItsVideo(t *testing.T) {
	r := &reader{hdr: "HDR10"}
	play := func(app string, video bool) string {
		o := model.Observation{State: model.StatePlaying, App: model.App{ID: app}}
		if video {
			o.Video = &model.Video{Codec: "HEVC"}
		}
		r.applyHDR(&o)
		if o.Video == nil {
			return ""
		}
		return o.Video.HDR
	}
	if got := play("prime", false); got != "" {
		t.Fatalf("no video: %q", got)
	}
	if got := play("prime", true); got != "HDR10" {
		t.Fatalf("its video: %q", got)
	}
	if got := play("youtube", true); got != "" {
		t.Fatalf("another app: %q", got)
	}
	if got := play("prime", true); got != "" {
		t.Fatalf("back to the first app with no new start: %q", got)
	}
}

// Prime's ad break, as the box showed it (2026-12-06 00:12, LuLaRich 1x4):
// still "playing", at speed 0, position frozen, seeking taken away. A
// pause in the episode keeps seeking.
func TestPrimeAdBreak(t *testing.T) {
	prime := func(state int, speed string, actions int) string {
		return `  Sessions Stack - have 1 sessions:
    PrimeVideo com.amazon.amazonvideo.livingroom/PrimeVideo (userId=0)
      package=com.amazon.amazonvideo.livingroom
      active=true
      state=PlaybackState {state=` + strconv.Itoa(state) + `, position=1658434, buffered position=0, speed=` + speed + `, updated=205906329, actions=` + strconv.Itoa(actions) + `, custom actions=[], active item id=-1, error=null}
      metadata: size=8, description=PrimeVideo, null, null
`
	}
	const front = " mResumedActivity: ActivityRecord{x u0 com.amazon.amazonvideo.livingroom/.Main t3}"
	read := func(sessions string) model.Observation {
		var o model.Observation
		parseState(stateOut(awake, front, "205910.000 1", sessions), &o)
		return o
	}
	if o := read(prime(3, "0.0", 1049095)); o.State != model.StatePlaying || !o.Ad || *o.Position != 1658434*time.Millisecond {
		t.Errorf("ad break: %+v", o)
	}
	if o := read(prime(3, "1.0", 1049455)); o.Ad {
		t.Errorf("the episode: %+v", o)
	}
	if o := read(prime(3, "0.0", 1049455)); o.Ad {
		t.Errorf("stalled with seeking: %+v", o)
	}
}

// A size or range the driver logged before the app started playing is an
// earlier video's: Plex read a 1080p film as 4K from a 4K file opened eight
// minutes before (2026-12-06). A pause keeps them; so does what was already
// playing when MiSalaTV started.
func TestStaleSizeIsDropped(t *testing.T) {
	r := &reader{}
	play := func(state model.PlayState, now float64) {
		o := model.Observation{State: state, App: model.App{ID: "plex"}}
		r.dropStale(&o, now)
	}
	r.res, r.hdr, r.hdrAt = &resEvent{at: 1000, width: 3840, height: 2160}, "SDR", 1000
	play(model.StatePlaying, 1010) // playing when MiSalaTV started
	if r.res == nil || r.hdr == "" {
		t.Fatal("dropped what was playing at the start")
	}
	play(model.StatePaused, 1100)
	play(model.StatePlaying, 1200)
	if r.res == nil {
		t.Fatal("a pause dropped the size")
	}
	play(model.StateIdle, 1300) // back to the menu
	play(model.StatePlaying, 1460)
	if r.res != nil || r.hdr != "" {
		t.Fatalf("the earlier video's size %+v and range %q stayed", r.res, r.hdr)
	}
	// a decoder record is written when a video ends: read before this
	// one started, it is the one before (The Odyssey's 4K on LuLaRich)
	r.video, r.videoApp, r.videoAt = &model.Video{Width: 3840}, "plex", 1450
	play(model.StateIdle, 1480)
	play(model.StatePlaying, 1500)
	if r.video != nil {
		t.Fatal("the earlier video's decoder record stayed")
	}
	r.res = &resEvent{at: 1502, width: 1920, height: 1080} // the new video's
	play(model.StatePlaying, 1510)
	if r.res == nil {
		t.Fatal("dropped the new video's size")
	}
}

// The decoder Plex holds open, as the box listed it (2026-12-06): the
// only place Plex's codec shows while it plays.
func TestLiveCodec(t *testing.T) {
	out := `20303
@@
    Pid: 16512
      Name: OMX.amlogic.hevc.decoder.awesome2.secure
        secure-codec/video-codec:[]:1
    Pid: 20303
      Name: c2.android.aac.decoder
        non-secure-codec/audio-codec:[]:1
      Name: OMX.amlogic.avc.decoder.awesome2
        non-secure-codec/video-codec:[]:1
        battery/video-codec:[]:1
    Pid: 21386
`
	if got := parseLiveCodec(out); got != "H.264" {
		t.Errorf("Plex: %q, want H.264", got)
	}
	if got := parseLiveCodec("16512\n@@\n" + out[strings.Index(out, "@@")+3:]); got != "HEVC" {
		t.Errorf("Prime: %q", got)
	}
	if got := parseLiveCodec("999\n@@\n" + out[strings.Index(out, "@@")+3:]); got != "" {
		t.Errorf("no decoder open: %q", got)
	}
	if got := parseLiveAudio(out); got != "AAC" {
		t.Errorf("audio: %q, want AAC", got)
	}
	if got := parseLiveAudio("16512\n@@\n" + out[strings.Index(out, "@@")+3:]); got != "" {
		t.Errorf("no audio decoder: %q", got)
	}
}

// Android 14 (the Mi Box after its 2026 update) names the screen's app
// topResumedActivity and writes the playback state as PLAYING(3).
func TestParseStateAndroid14(t *testing.T) {
	sessions := `MEDIA SESSION SERVICE (dumpsys media_session)
  Sessions Stack - have 2 sessions:
    starboard com.google.android.youtube.tv/starboard (userId=0)
      ownerPid=5232, ownerUid=10068, userId=0
      package=com.google.android.youtube.tv
      active=true
      state=PlaybackState {state=PLAYING(3), position=353, buffered position=0, speed=1.0, updated=1022723, actions=382, custom actions=[], active item id=-1, error=null}
      metadata: size=5, description=Match highlights, Sports channel, null
    Netflix media session com.netflix.ninja/Netflix media session (userId=0)
      ownerPid=4469, ownerUid=10059, userId=0
      package=com.netflix.ninja
      state=PlaybackState {state=STOPPED(1), position=0, buffered position=0, speed=1.0, updated=993643, actions=1049468, custom actions=[], active item id=-1, error=null}
`
	var o model.Observation
	parseState(stateOut(awake, "    topResumedActivity=ActivityRecord{79c79f2 u0 com.google.android.youtube.tv/com.google.android.apps.youtube.tv.activity.MainActivity t11155}", "1032.72 9000.00", sessions), &o)
	if o.State != model.StatePlaying || o.App.ID != "com.google.android.youtube.tv" || o.Hint.Title != "Match highlights" {
		t.Fatalf("observation %+v", o)
	}
	if o.Position == nil || *o.Position != 10350*time.Millisecond {
		t.Errorf("position %v", o.Position)
	}
	var p model.Observation
	paused := strings.Replace(sessions, "PLAYING(3)", "PAUSED(2)", 1)
	parseState(stateOut(awake, "  ResumedActivity: ActivityRecord{79c79f2 u0 com.google.android.youtube.tv/.Main t1}", "1032.72 9000.00", paused), &p)
	if p.State != model.StatePaused {
		t.Errorf("paused: %+v", p)
	}
}

// Infamia, 2026-12-18: episode 4 ended in 4K, and episode 5 opened a minute
// later in 1440p with that 4K as its size.
func TestKernelPictureOfTheVideoBefore(t *testing.T) {
	r := &reader{}
	play := func(state model.PlayState, title string, pos time.Duration, now float64) {
		o := model.Observation{State: state, App: model.App{ID: "com.wbd.stream"}, Position: &pos}
		o.Hint.Title, o.Hint.Subtitle = title, "Infamia"
		r.dropStale(&o, now)
	}
	before := kernelPic{width: 3840, height: 1634, resAt: 1000, hdr: "HDR10", hdrAt: 1000}
	play(model.StatePlaying, "Abyss", 50*time.Minute, 1010)
	if p := r.current(before); p.width != 3840 || p.hdr == "" {
		t.Fatalf("what plays when MiSalaTV starts lost its picture: %+v", p)
	}
	play(model.StateIdle, "", 0, 1030)
	play(model.StatePlaying, "Earth", 0, 1080)
	if p := r.current(before); p.width != 0 || p.hdr != "" {
		t.Fatalf("the episode before's picture stayed: %+v", p)
	}
	own := kernelPic{width: 2560, height: 1090, resAt: 1082, hdr: "HDR10", hdrAt: 1082}
	if p := r.current(own); p != own {
		t.Fatalf("its own picture: %+v", p)
	}
	// it goes on to the next by itself, named 30 s late; its line came as
	// it started, and the TV stays in HDR with no line of its own
	play(model.StatePlaying, "Earth", 52*time.Minute, 4200)
	play(model.StatePlaying, "Infamy", 30*time.Second, 4230)
	if p := r.current(own); p.width != 0 || p.hdr != "HDR10" {
		t.Fatalf("after going on to the next: %+v", p)
	}
	next := kernelPic{width: 1920, height: 818, resAt: 4201}
	if p := r.current(next); p.width != 1920 {
		t.Fatalf("the next one's own size dropped: %+v", p)
	}
	// a new name halfway (a resumed title) says nothing about the size
	play(model.StatePlaying, "Infamy, renamed", 20*time.Minute, 5400)
	if p := r.current(next); p.width != 1920 {
		t.Fatalf("a new name halfway dropped the size: %+v", p)
	}
}
