package androidtv

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Snapshot is the box's state: what `dumpsys` says over ADB, or what
// MiSalaTV's own app on the box reads from Android (MediaSessionManager,
// with notification access) and reports. Both go through the same rules.
type Snapshot struct {
	// At is when it was taken (Unix ms); 0 = now. The app keeps what it
	// reads while MiSalaTV's computer is off and hands it over later.
	At    int64 `json:"at,omitempty"`
	Awake bool  `json:"awake"` // the screen is on (PowerManager.isInteractive)
	// Front is the package of the app in front; "" when the platform does
	// not say (the app on the box without usage access): then the app with
	// a playing session, else a paused one.
	Front    string    `json:"front,omitempty"`
	UptimeMS float64   `json:"uptime_ms"` // SystemClock.elapsedRealtime, the clock of Session.Updated
	Sessions []Session `json:"sessions"`
	// Shell is what the app on the box read about quality (the decoders,
	// the layers on screen, the audio), by the command it ran; only with
	// the DUMP permission, which MiSalaTV grants it over ADB once.
	Shell map[string]string `json:"shell,omitempty"`
	// Dump says whether the app holds that permission (nil: an app from
	// before it asked).
	Dump *bool `json:"dump,omitempty"`
}

// Session is one media session (MediaController).
type Session struct {
	Package string `json:"package"`
	// State is PlaybackState's: 3 playing, 2 paused, 6 buffering, 1 stopped.
	State    int     `json:"state"`
	Position float64 `json:"position"` // ms at Updated; -1 unknown
	Speed    float64 `json:"speed"`
	Updated  float64 `json:"updated"` // elapsedRealtime of Position, ms
	Actions  int64   `json:"actions"` // PlaybackState actions; -1 unknown
	Title    string  `json:"title,omitempty"`
	Subtitle string  `json:"subtitle,omitempty"`
	// Duration is the title's length (ms), where Android stops the position
	// it gives an app; 0 unknown (ADB, an app from before it was sent).
	Duration float64 `json:"duration,omitempty"`
	// Tag is the session's own name (MediaController.getTag): Prime's
	// phone app makes a player session per playback, its tag ending in a
	// new id, while it publishes no title.
	Tag string `json:"tag,omitempty"`
	// Item is PlaybackState's active queue item: Tubi puts there its own
	// number for the title. 0 none, or an app from before it was sent.
	Item int64 `json:"item,omitempty"`
}

// Local is what MiSalaTV's app on a TV reports: the TV MiSalaTV runs on
// (inside the app), or a box whose app sends here (then the ADB Source
// steps aside while it reports). The app reports on every change and every
// few seconds.
type Local struct {
	DeviceID int64
	// OffWhenSilent: the TV reads as off when the app stops reporting for
	// staleAfter (it is the only way to know the TV). Without it, silence
	// just ends the app's turn (ADB takes over).
	OffWhenSilent bool
	in            chan Snapshot
	last          atomic.Int64 // when the latest report arrived (Unix ns)
	needsDump     atomic.Bool  // the app said it lacks the DUMP permission
	kmu           sync.Mutex
	kpic          kernelPic  // picture the kernel log last named (ADB reads it; the app cannot)
	sound         soundMeter // the audio output ADB reads, for the same reason
	from          string     // the address the app last reported from (a box on the network)
	fromAt        time.Time
	ask           string     // the app that may play without saying so (silentApp)
	silent        silentPlay // what ADB saw of it
	askAds        string     // the app playing whose ads ADB should look for (splicedApp)
	ads           adLook     // what it saw
}

// kernelPic is the video the Amlogic driver is decoding: size and range,
// with the time each was logged (Unix seconds).
type kernelPic struct {
	hdr           string
	hdrAt         float64
	width, height int
	resAt         float64
	codec         string
}

// NeedsDump says the app on the box reported lately without the DUMP
// permission it reads quality with: MiSalaTV can grant it over ADB.
func (l *Local) NeedsDump() bool { return l.Recent() && l.needsDump.Load() }

const staleAfter = 30 * time.Second

// NewLocal makes the source for the TV MiSalaTV runs on.
func NewLocal(deviceID int64) *Local {
	return &Local{DeviceID: deviceID, OffWhenSilent: true, in: make(chan Snapshot, 64)}
}

// Kind implements source.Source.
func (l *Local) Kind() string { return "androidtv" }

// Report hands over the TV's state now; if the reader is behind, the
// oldest waiting state gives way.
func (l *Local) Report(s Snapshot) {
	l.last.Store(time.Now().UnixNano())
	l.noteDump(s)
	for {
		select {
		case l.in <- s:
			return
		default:
		}
		select {
		case <-l.in:
		default:
		}
	}
}

// Feed hands over states in order, none dropped (what the app kept while
// this computer was off), waiting for the reader.
func (l *Local) Feed(ctx context.Context, snaps []Snapshot) error {
	for _, s := range snaps {
		l.last.Store(time.Now().UnixNano())
		l.noteDump(s)
		select {
		case l.in <- s:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// silentApp is the app ADB should look at now, or "".
func (l *Local) silentApp() string {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.ask
}

// noteSilent keeps what ADB saw of app (silentCmd's output).
func (l *Local) noteSilent(out, app string, now time.Time) {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	was := l.silent
	if was.app != app || now.Sub(was.at) >= staleAfter {
		was = silentPlay{state: model.StateIdle}
	}
	l.silent = parseSilent(out, app, was.state)
	l.silent.addAds(out, was)
	l.silent.at = now
}

// splicedApp is the app whose ads ADB should look for now, or "".
func (l *Local) splicedApp() string {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.askAds
}

// noteAds keeps what ADB saw of a spliced app (adLookCmd's output).
func (l *Local) noteAds(out, app string) {
	look, _ := parseAdLook(out, app)
	l.kmu.Lock()
	l.ads = look
	l.kmu.Unlock()
}

func (l *Local) adsNow() adLook {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.ads
}

// silentNow is what ADB saw of the snapshot's silent app around then.
func (l *Local) silentNow(s Snapshot, at time.Time) (silentPlay, bool) {
	app := silentApp(s)
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.silent, app != "" && l.silent.app == app && at.Sub(l.silent.at).Abs() < silentFor
}

func (l *Local) noteDump(s Snapshot) {
	l.kmu.Lock()
	l.ask, l.askAds = silentApp(s), splicedApp(s)
	l.kmu.Unlock()
	if s.Dump != nil {
		l.needsDump.Store(!*s.Dump)
	}
}

// noteKernel keeps the picture ADB read from the kernel log. An empty
// read (the buffer wrapped) does not wipe a picture already in hand.
func (l *Local) noteKernel(p kernelPic) {
	if p.hdr == "" && p.width == 0 {
		return
	}
	l.kmu.Lock()
	l.kpic = p
	l.kmu.Unlock()
}

// noteSound keeps what ADB read of the audio output (soundCmd).
func (l *Local) noteSound(out string, now time.Time) {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	l.sound.read(out, float64(now.UnixNano())/1e9)
}

func (l *Local) soundNow() soundMeter {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.sound
}

func (l *Local) kernel() kernelPic {
	l.kmu.Lock()
	defer l.kmu.Unlock()
	return l.kpic
}

// NoteFrom keeps the address the box's app reported from (its token was
// checked): where the box is, when its address changes.
func (l *Local) NoteFrom(ip string) {
	if net.ParseIP(ip) == nil {
		return // through the relay: no address
	}
	l.kmu.Lock()
	l.from, l.fromAt = ip, time.Now()
	l.kmu.Unlock()
}

// From is the address the box's app reported from in the last day, or "".
func (l *Local) From() string {
	if l == nil {
		return ""
	}
	l.kmu.Lock()
	defer l.kmu.Unlock()
	if time.Since(l.fromAt) > 24*time.Hour {
		return ""
	}
	return l.from
}

// Recent says the app reported within staleAfter: it has the TV.
func (l *Local) Recent() bool {
	t := l.last.Load()
	return t != 0 && time.Since(time.Unix(0, t)) < staleAfter
}

// Run implements source.Source: one observation per report, at the time it
// was taken.
func (l *Local) Run(ctx context.Context, emit func(model.Observation)) error {
	r := &reader{seenCodecs: map[string]bool{}}
	var sh appShell    // what the app read last
	var shAt time.Time // when it came
	stale := time.NewTimer(staleAfter)
	defer stale.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-stale.C:
			if l.OffWhenSilent {
				emit(model.Observation{DeviceID: l.DeviceID, At: time.Now(), State: model.StateOff})
			}
			stale.Reset(staleAfter)
		case s := <-l.in:
			at := time.Now()
			if s.At > 0 && s.At < at.UnixMilli() {
				at = time.UnixMilli(s.At)
			}
			o := model.Observation{DeviceID: l.DeviceID, At: at}
			smp := applySnapshot(s, &o)
			r.rebase(&o, smp)
			r.dropStuck(&o, smp)
			r.takeOutAds(&o, l.adsNow(), smp)
			p, seen := l.silentNow(s, at)
			if seen {
				p.apply(&o)
			}
			// just started, with an app ADB has yet to look at: not a first
			// look yet, or what plays since before would seem to start now
			if r.looked || seen || silentApp(s) == "" {
				r.dropStale(&o, float64(at.UnixNano())/1e9)
			}
			if len(s.Shell) > 0 {
				// the same reads as over ADB (the app sends them once
				// every 10 s or so; the kernel log is not the app's),
				// after the app playing is known (the decoders are its)
				sh, shAt = appShell(s.Shell), at
				r.formats(sh)
			}
			if sh != nil && at.Sub(shAt) < 30*time.Second {
				r.decorate(&o)
				surface(&o, sh) // the layer on screen: size and range
			}
			// The kernel log names the plane SurfaceFlinger cannot see.
			applyKernel(&o, r.current(l.kernel()))
			r.applySound(&o, l.soundNow())
			emit(o)
			stale.Reset(staleAfter)
		}
	}
}

// appShell is what MiSalaTV's app on the box ran itself (Snapshot.Shell):
// the output of each command, by the command.
type appShell map[string]string

func (a appShell) Shell(cmd string, _ time.Duration) (string, error) {
	if out, ok := a[cmd]; ok {
		return out, nil
	}
	return "", errNotRun
}

var errNotRun = errors.New("androidtv: the app did not run that command")

var (
	reLayer = regexp.MustCompile(`^\* Layer \S+ \((.*)\)\s*$`)
	reCrop  = regexp.MustCompile(`geomContentCrop=\[0 0 (\d+) (\d+)\]`)
	reSpace = regexp.MustCompile(`dataspace=([^(]*?)\s*(?:\(|$)`)
)

// surfaceVideo reads SurfaceCmd's output for app's video: the biggest of
// its SurfaceView layers with a picture, its size and its range ("HDR10",
// "HLG", "" for SDR). ok is false when the app shows no such layer (a
// player that hands the picture to the hardware directly).
func surfaceVideo(out, app string) (w, h int, hdr string, ok bool) {
	in := false
	var cw, ch int
	space := ""
	done := func() {
		if in && cw*ch > w*h {
			w, h, ok = cw, ch, true
			hdr = rangeOf(space)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if m := reLayer.FindStringSubmatch(line); m != nil {
			done()
			in, cw, ch, space = strings.Contains(m[1], "SurfaceView["+app+"/"), 0, 0, ""
			continue
		}
		if !in {
			continue
		}
		if m := reCrop.FindStringSubmatch(line); m != nil {
			cw, _ = strconv.Atoi(m[1])
			ch, _ = strconv.Atoi(m[2])
		}
		if m := reSpace.FindStringSubmatch(line); m != nil && space == "" {
			space = m[1]
		}
	}
	done()
	return w, h, hdr, ok
}

func rangeOf(space string) string {
	s := strings.ToUpper(space)
	switch {
	case strings.Contains(s, "PQ") || strings.Contains(s, "2084"):
		return "HDR10"
	case strings.Contains(s, "HLG"):
		return "HLG"
	}
	return ""
}

// applyKernel fills a playing or paused observation from the kernel log.
// The last line is the video now decoding. SurfaceFlinger does not see a
// protected plane, so its layer is the overlay (often 1080p, sRGB) while
// the decoder is in 4K HDR. A new video logs its own line within a few
// seconds; until then it has none (reader.current).
func applyKernel(o *model.Observation, p kernelPic) {
	if (o.State != model.StatePlaying && o.State != model.StatePaused) || (p.hdr == "" && p.width == 0) {
		return
	}
	if o.Video == nil {
		o.Video = &model.Video{}
	}
	if p.width > 0 {
		o.Video.Width, o.Video.Height = p.width, p.height
		if p.codec != "" && o.Video.Codec == "" {
			o.Video.Codec = p.codec
		}
	}
	if p.hdr != "" {
		o.Video.HDR = p.hdr
	}
}

// surface gives a playing observation the size and range of its app's
// video layer, as the app on the box read it.
func surface(o *model.Observation, sh appShell) {
	out, ok := sh[SurfaceCmd]
	if !ok || o.State != model.StatePlaying || o.App.ID == "" {
		return
	}
	w, h, hdr, ok := surfaceVideo(out, o.App.ID)
	if !ok {
		return
	}
	if o.Video == nil {
		o.Video = &model.Video{}
	}
	o.Video.Width, o.Video.Height = w, h
	if hdr != "" {
		o.Video.HDR = hdr
	}
}
