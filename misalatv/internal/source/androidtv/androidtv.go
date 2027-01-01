// Package androidtv listens to an Android TV / Google TV box over ADB: the
// app in front and the media session it publishes (state, real position
// and, when the app provides it, title and subtitle), plus the decoder's
// format (codec, resolution) and the content's dynamic range.
package androidtv

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/bits"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// KnownApps names the streaming apps by package.
var KnownApps = map[string]string{
	"com.netflix.ninja":                          "Netflix",
	"com.wbd.stream":                             "HBO Max",
	"com.hbo.hbonow":                             "HBO Max",
	"com.disney.disneyplus":                      "Disney+",
	"com.amazon.amazonvideo.livingroom":          "Prime Video",
	"com.apple.atve.androidtv.appletv":           "Apple TV",
	"com.univision.prendetv":                     "ViX",
	"com.tubitv":                                 "Tubi",
	"com.mercadolibre.mercadoplay":               "Mercado Play",
	"com.clarovideo.androidtv":                   "Claro Video",
	"com.crunchyroll.crunchyroid":                "Crunchyroll",
	"com.google.android.youtube.tv":              "YouTube",
	"com.plexapp.android":                        "Plex",
	"com.edde746.plezy":                          "Plezy",
	"com.nbcu.tve.usatv.androidtv":               "USA Network",
	"com.channel4.ondemand":                      "Channel 4",
	"ca.cbc.android.cbctv":                       "CBC Gem",
	"no.nrk.tv":                                  "NRK TV",
	"com.cbs.ott":                                "Paramount+",
	"com.hulu.livingroomplus":                    "Hulu",
	"com.mubi":                                   "MUBI",
	"com.peacocktv.peacockandroid":               "Peacock",
	"com.vidio.android.tv":                       "Vidio",
	"com.stremio.one":                            "Stremio",
	"tv.pluto.android":                           "Pluto TV",
	"com.spotify.tv.android":                     "Spotify",
	"tv.mirada.iris.android.inspire.izzitv.byod": "izzi tv",
	// Fire TV's own versions
	"com.amazon.firebat":            "Prime Video",
	"com.amazon.avod":               "Prime Video",
	"com.amazon.firetv.youtube":     "YouTube",
	"com.apple.atve.amazon.appletv": "Apple TV",
	"com.hulu.plus":                 "Hulu", // the phone app too
	// the same services' phone apps (MiSalaTV's phone app)
	"com.netflix.mediaclient":          "Netflix",
	"com.amazon.avod.thirdpartyclient": "Prime Video",
	"com.apple.atve.android.appletv":   "Apple TV",
	"com.google.android.youtube":       "YouTube",
	"com.clarovideo.android":           "Claro Video",
	"com.univision.prendetv.mobile":    "ViX",
}

// systemPackages are launchers, settings and the assistant.
var systemPackages = []string{"com.android.", "com.google.android.tvlauncher", "com.google.android.apps.tv.launcherx",
	"com.google.android.katniss", "com.mitv.", "com.xiaomi.", "android"}

// Source watches one box.
type Source struct {
	Addr     string // host:port, port 5555 by default
	DeviceID int64
	// KeyPath is the adb private key; created (with .pub) if missing.
	// The first connection shows "Allow USB debugging?" on the TV.
	KeyPath string
	Poll    time.Duration // 0 = 5 s
	Retry   time.Duration // between connection attempts; 0 = 30 s
	Log     *slog.Logger

	// formats runs every this many polls (decoder records, HDR); 0 = 6.
	FormatsEvery int

	// Serial is the box's hardware serial (ro.serialno), "" until learnt.
	Serial string
	// Find lists the local network's hosts (or host:port) with ADB open, where the box may
	// be when it stops answering at Addr (the router gave it another
	// address). nil = never look.
	Find func(ctx context.Context) []string
	// Moved is told the box's address and serial when either is new, to
	// save them.
	Moved func(addr, serial string)
	// App is what MiSalaTV's app on the box reports, nil = no app: while it
	// reports, ADB does not read state (the app knows better, and needs no
	// "Allow debugging"). ADB still reads the kernel log: on Android 14
	// that is the only place the picture's size and range are, the app
	// cannot read it, and SurfaceFlinger does not see a protected plane.
	// When the app stops, ADB takes over the state too.
	App *Local
	// WaitForApp: a linked app gets this long after a start to hand over
	// what it kept, before ADB reads the box (so the history stays in
	// order).
	WaitForApp time.Duration
	// Release is the app this MiSalaTV installs on the box when it is
	// missing or older; nil = never.
	Release *AppRelease
	// AppInstalled is told the box's address when MiSalaTV just installed
	// its app there: the app's pairing from it needs no code.
	// code reads, over ADB, the code the app shows for its pairing request
	// id: only a caller with DUMP (ADB, the system) can read it, so the
	// app knows its link was allowed by the MiSalaTV that installed it.
	AppInstalled func(host string, code func(ctx context.Context, id string) string)

	appBusy atomic.Bool
	addrMu  sync.Mutex // Addr changes when the box is found elsewhere
	// appLater: how soon to look at the box's app again (a time.Duration) when
	// the last look got nowhere; 0 = after appEvery
	appLater atomic.Int64

	soundAt  time.Time // when the audio output was last read (soundCmd)
	adsAt    time.Time // when the ads of an app were last looked for (adLookCmd)
	silentAt time.Time // when an app that may play unsaid was last looked at (silentCmd)
}

// lookFirst and lookMax pace the search for a box that stopped answering:
// soon after it goes, then less often while it stays away (it may be off).
const (
	lookAfter = 2 // failed connections before looking
	lookFirst = time.Minute
	lookMax   = 10 * time.Minute
)

// Kind implements source.Source.
func (s *Source) Kind() string { return "androidtv" }

func (s *Source) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Source) addr() string {
	s.addrMu.Lock()
	defer s.addrMu.Unlock()
	if _, _, err := net.SplitHostPort(s.Addr); err == nil {
		return s.Addr
	}
	return net.JoinHostPort(s.Addr, "5555")
}

// Run implements source.Source.
func (s *Source) Run(ctx context.Context, emit func(model.Observation)) error {
	key, err := LoadOrCreateKey(s.KeyPath)
	if err != nil {
		return err
	}
	poll := s.Poll
	if poll <= 0 {
		poll = 5 * time.Second
	}
	every := s.FormatsEvery
	if every <= 0 {
		every = 6
	}
	r := &reader{seenCodecs: map[string]bool{}}
	var conn *adbConn
	var retryAt, lookAt time.Time
	fails, lookEvery, warned := 0, lookFirst, false
	savedAddr := s.addr()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	if s.App != nil {
		go s.App.Run(ctx, emit)
	}
	waitUntil := time.Now().Add(s.WaitForApp)
	var grantAt, appAt time.Time
	kernelOn := false
	checkApp := func(now time.Time) {
		if in := time.Duration(s.appLater.Swap(0)); in > 0 {
			appAt = now.Add(in)
		}
		if !now.Before(appAt) {
			appAt = now.Add(appEvery)
			s.checkApp(ctx, key)
		}
	}
	for n := 0; ; n++ {
		now := time.Now()
		if s.App != nil && (s.App.Recent() || now.Before(waitUntil)) {
			// State comes from the app. The kernel log does not: without
			// it the card shows the overlay SurfaceFlinger can see (1080p,
			// no range) while the decoder is in 4K HDR.
			if s.App.Recent() {
				if !kernelOn {
					kernelOn = true
					s.log().Info("Android TV: the app reports playback; ADB reads the kernel log")
				}
				s.readKernel(ctx, &conn, key, &retryAt)
			} else if conn != nil {
				conn.Close()
				conn = nil
			}
			if s.App.NeedsDump() && !now.Before(grantAt) {
				grantAt = now.Add(10 * time.Minute) // once; again only if it did not take
				s.grantDump(ctx, key)
			}
			checkApp(now) // a newer release of the app
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
			}
			continue
		}
		kernelOn = false
		if conn == nil && !now.Before(retryAt) {
			c, err := dialADB(ctx, s.addr(), key, 60*time.Second)
			if err != nil {
				s.log().Debug("Android TV unavailable", "addr", s.addr(), "err", err)
				if errors.Is(err, ErrUnauthorized) {
					s.log().Warn("Android TV: allow USB debugging for this computer on the TV", "addr", s.addr())
				}
				retry := s.Retry
				if retry <= 0 {
					retry = 30 * time.Second
				}
				retryAt = now.Add(retry)
				fails++
				if fails >= lookAfter && s.Find != nil && !now.Before(lookAt) {
					if c, addr := s.look(ctx, key); c != nil {
						s.log().Info("Android TV found at a new address", "from", s.addr(), "to", addr)
						conn = c
						s.addrMu.Lock()
						s.Addr = addr
						s.addrMu.Unlock()
					} else {
						lookAt, lookEvery = now.Add(lookEvery), min(2*lookEvery, lookMax)
						if !warned {
							warned = true
							s.log().Info("Android TV not found on the local network: it is off, or on another network "+
								"(a repeater or guest Wi-Fi), or a VPN on it blocks the local network", "last", s.addr())
						}
					}
				}
			} else {
				conn = c
			}
			if conn != nil {
				s.log().Info("connected to Android TV", "addr", s.addr())
				checkApp(now)
				fails, lookAt, lookEvery, warned = 0, time.Time{}, lookFirst, false
				if serial := serialOf(conn); serial != "" && (serial != s.Serial || s.addr() != savedAddr) {
					s.Serial, savedAddr = serial, s.addr()
					if s.Moved != nil {
						s.Moved(s.addr(), serial)
					}
				}
			}
		}
		o := model.Observation{DeviceID: s.DeviceID, At: now, State: model.StateOff}
		if conn != nil {
			if n%every == 0 {
				r.formats(conn)
			}
			if err := r.read(conn, &o); err != nil {
				s.log().Debug("Android TV read failed", "err", err)
				conn.Close()
				conn, o = nil, model.Observation{DeviceID: s.DeviceID, At: now, State: model.StateOff}
			}
		}
		emit(o)
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// kernelPictureCmd is the kernel log of the picture now decoding: its size
// (`visible(W x H)`) and its range (`DV: [` up to Android 11, the HDMI
// packet's transfer function on 14). The app on the box cannot run it.
const kernelPictureCmd = `logcat -d -b kernel -v epoch | grep -E 'visible\(|video changed to|DV: \[|hdmitx_set_drm_pkt: tf=' | tail -40`

// readKernel keeps the kernel picture current while the app reports state.
// A failed dial waits; a failed read drops the connection and tries again.
func (s *Source) readKernel(ctx context.Context, conn **adbConn, key *Key, retryAt *time.Time) {
	if *conn == nil {
		if time.Now().Before(*retryAt) {
			return
		}
		c, err := dialADB(ctx, s.addr(), key, 10*time.Second)
		if err != nil {
			s.log().Debug("Android TV kernel log unavailable", "addr", s.addr(), "err", err)
			*retryAt = time.Now().Add(30 * time.Second)
			return
		}
		*conn = c
	}
	out, err := (*conn).Shell(kernelPictureCmd, 20*time.Second)
	if err != nil {
		(*conn).Close()
		*conn = nil
		return
	}
	if p, ok := parseKernel(out); ok {
		s.App.noteKernel(p)
	}
	if app, now := s.App.silentApp(), time.Now(); app != "" && now.Sub(s.silentAt) >= silentEvery {
		s.silentAt = now
		if out, err := (*conn).Shell(silentCmd(app), 20*time.Second); err == nil {
			s.App.noteSilent(out, app, now)
		}
	}
	if app, now := s.App.splicedApp(), time.Now(); app != "" && now.Sub(s.adsAt) >= adLookGap {
		s.adsAt = now
		if out, err := (*conn).Shell(adLookCmd, 20*time.Second); err == nil {
			s.App.noteAds(out, app)
		}
	}
	if now := time.Now(); now.Sub(s.soundAt) >= 10*time.Second {
		s.soundAt = now
		if out, err := (*conn).Shell(soundCmd, 20*time.Second); err == nil {
			s.App.noteSound(out, now)
		}
	}
}

// parseKernel is the latest size and range in one kernel-log dump. ok is
// false when the dump names neither (the buffer wrapped, or nothing plays).
func parseKernel(out string) (kernelPic, bool) {
	var p kernelPic
	if evs, _ := parseRes(out, 0); len(evs) > 0 {
		e := evs[len(evs)-1]
		p.width, p.height, p.codec, p.resAt = e.width, e.height, e.codec, e.at
	}
	if evs, _ := parseHDR(out, 0); len(evs) > 0 {
		e := evs[len(evs)-1]
		p.hdr, p.hdrAt = e.format, e.at
	}
	return p, p.hdr != "" || p.width > 0
}

// grantDump gives MiSalaTV's app on the box the DUMP permission, once,
// over ADB: with it the app reads the picture's size, range, codec and
// audio as ADB does (Android lets ADB grant it to an app that asks for it
// in its manifest; nothing else on the box changes). pm revoke takes it
// back.
func (s *Source) grantDump(ctx context.Context, key *Key) {
	c, err := dialADB(ctx, s.addr(), key, 10*time.Second)
	if err != nil {
		s.log().Debug("Android TV: could not reach the box to let the app read quality", "err", err)
		return
	}
	defer c.Close()
	out, err := c.Shell("pm grant "+AppPackage+" android.permission.DUMP", 20*time.Second)
	if err != nil || strings.TrimSpace(out) != "" {
		s.log().Info("Android TV: the app could not be let read quality", "err", err, "out", strings.TrimSpace(out))
		return
	}
	s.log().Info("Android TV: misala.tv's app on the box may now read the picture's quality")
}

// AppPackage is MiSalaTV's app for TVs.
const AppPackage = "tv.misala.androidtv"

// look tries the hosts Find gives, with the saved key only (no prompt on a
// box that does not trust it), and keeps the one with the box's serial.
// With no serial learnt yet, the first box that trusts the key is it.
func (s *Source) look(ctx context.Context, key *Key) (*adbConn, string) {
	port := "5555"
	if _, p, err := net.SplitHostPort(s.addr()); err == nil {
		port = p
	}
	// Dialing a host signs what it sends with the key the box trusts, so
	// one that relays it to the box would get in as MiSalaTV. With the
	// box's app reporting, only the address it reports from is tried;
	// the network is searched only for a box without the app.
	hosts := s.Find(ctx)
	if from := s.App.From(); from != "" {
		hosts = []string{from}
	}
	for _, h := range hosts {
		addr := h
		if _, _, err := net.SplitHostPort(h); err != nil {
			addr = net.JoinHostPort(h, port)
		}
		if addr == s.addr() {
			continue
		}
		c, err := dialADB(ctx, addr, key, 0)
		if err != nil {
			continue
		}
		if s.Serial == "" || serialOf(c) == s.Serial {
			return c, addr
		}
		c.Close()
	}
	return nil, ""
}

func serialOf(c *adbConn) string {
	out, err := c.Shell("getprop ro.serialno", 5*time.Second)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// reader keeps what it needs between polls.
type reader struct {
	stuck      stuckAt // a player that says it plays at a place that does not move
	seenCodecs map[string]bool
	codecsRead bool
	video      *model.Video // last decoder format for the app in front
	videoApp   string
	videoAt    float64 // when MiSalaTV read that record (Unix seconds)
	hdr        string  // dynamic range of the content now playing
	hdrLast    float64
	hdrApp     string // app it belongs to (the one playing when it was first applied)
	hdrAt      float64
	liveCodec  string    // the video decoder the app playing holds open right now
	liveApp    string    // that app
	liveAudio  string    // the audio decoder it holds open ("" = none, or passthrough)
	playApp    string    // app playing (or paused) now
	playSince  float64   // when it started playing, Unix seconds; 0 = before MiSalaTV looked
	looked     bool      // a first state was read
	playTitle  string    // the title it gave last
	titleSince float64   // when that title started, if the app went on to it by itself
	res        *resEvent // picture size the driver decodes right now (adaptive streaming moves it)
	resLast    float64
	resApp     string                 // app the live size belongs to (the one playing when it was first applied)
	audioCh    int                    // its channels, when the box says
	sound      soundMeter             // its channels and bitrate, over ADB
	audio      string                 // compressed format the box sends to the TV right now ("" = PCM or nothing)
	audioByApp map[string]string      // last audio decoder each app released (Opus, AAC): what it decodes itself
	stamp      map[string]float64     // last position timestamp each app published
	skew       map[string]float64     // how far behind the box's clock each app stamps (ms)
	clocks     map[string]*titleClock // each app's playing clock (reanchor)
	silent     silentPlay             // an app that plays without saying so (silent.go)
	ads        adLook                 // an app whose clock runs through its ads (ads.go)
	adsAt      time.Time
	adsWait    float64 // box uptime since when such an app plays with no look at it
}

const stateCmd = "dumpsys power | grep -m1 mWakefulness=; echo @@; " +
	"dumpsys activity activities | grep -m1 ResumedActivity; echo @@; " + // mResumedActivity up to Android 11, topResumedActivity on 14
	"cat /proc/uptime; echo @@; dumpsys media_session"

func (r *reader) read(c *adbConn, o *model.Observation) error {
	out, err := c.Shell(stateCmd, 20*time.Second)
	if err != nil {
		return err
	}
	snap := snapshotOf(out)
	smp := applySnapshot(snap, o)
	r.rebase(o, smp)
	r.dropStuck(o, smp)
	r.takeOutAds(o, r.readAds(c, snap), smp)
	r.readSilent(c, snap, o)
	r.dropStale(o, float64(time.Now().UnixNano())/1e9)
	r.decorate(o)
	return nil
}

// decorate gives the observation the quality read last (formats): the
// decoder's size and codec, the driver's live size and range, the audio.
func (r *reader) decorate(o *model.Observation) {
	// A decoder record is written when the decoder is released, at the end
	// of a video: it describes the video before, so it only stands for the
	// one playing (or paused) now when it was read after that one started.
	if o.App.ID != "" && o.App.ID == r.playApp && r.videoApp == o.App.ID && r.video != nil {
		v := *r.video
		o.Video = &v
	}
	if o.State == model.StatePlaying && r.res != nil && r.resApp != "" && r.resApp != o.App.ID {
		r.res = nil // another app took over and has not logged a size of its own
	}
	if o.State == model.StatePlaying && r.res != nil {
		r.resApp = o.App.ID
		if o.Video == nil {
			o.Video = &model.Video{Codec: r.res.codec}
		}
		if o.Video.Codec == "" {
			o.Video.Codec = r.res.codec
		}
		o.Video.Width, o.Video.Height = r.res.width, r.res.height
	}
	if a, ch := r.audioFor(o.App.ID); o.State == model.StatePlaying && a != "" {
		if o.Video == nil {
			o.Video = &model.Video{}
		}
		o.Video.Audio, o.Video.AudioChannels = a, ch
		r.applySound(o, r.sound)
	}
	r.applyHDR(o)
	if o.State == model.StatePlaying && r.liveCodec != "" && r.liveApp == o.App.ID {
		if o.Video == nil {
			o.Video = &model.Video{}
		}
		o.Video.Codec = r.liveCodec
	}
}

var validPkg = regexp.MustCompile(`^[\w.]+$`)

// liveCodecs names the decoders apps open (`dumpsys media.resource_manager`).
var liveCodecs = []struct{ part, name string }{
	{"dolby-vision", "Dolby Vision"}, {"dvhe", "Dolby Vision"}, {"avc", "H.264"}, {"h264", "H.264"},
	{"hevc", "HEVC"}, {"h265", "HEVC"}, {"av1", "AV1"}, {"vp9", "VP9"}, {"mpeg2", "MPEG-2"},
}

// parseLiveCodec reads the video decoder a process holds open now, from
// "pidof <app>; echo @@; dumpsys media.resource_manager" (Pid, Name and
// resource lines): what plays now, unlike media.metrics, which is written
// when a decoder is released. Plex reads as H.264 here and nowhere else.
func parseLiveCodec(out string) string {
	parts := strings.SplitN(out, "@@", 2)
	if len(parts) < 2 {
		return ""
	}
	pids := strings.Fields(parts[0])
	in, name := false, ""
	for _, line := range strings.Split(parts[1], "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Pid:"):
			in = slices.Contains(pids, strings.TrimSpace(strings.TrimPrefix(line, "Pid:")))
		case !in:
		case strings.HasPrefix(line, "Name:"):
			name = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "Name:")))
		case strings.Contains(line, "video-codec") && name != "":
			for _, c := range liveCodecs {
				if strings.Contains(name, c.part) {
					return c.name
				}
			}
		}
	}
	return ""
}

// parseLiveAudio is the audio decoder the app's processes hold open
// (`dumpsys media.resource_manager`, as for parseLiveCodec), named by
// audioByCodec; "" when none.
func parseLiveAudio(out string) string {
	parts := strings.SplitN(out, "@@", 2)
	if len(parts) < 2 {
		return ""
	}
	pids := strings.Fields(parts[0])
	in, name := false, ""
	for _, line := range strings.Split(parts[1], "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Pid:"):
			in = slices.Contains(pids, strings.TrimSpace(strings.TrimPrefix(line, "Pid:")))
		case !in:
		case strings.HasPrefix(line, "Name:"):
			name = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "Name:")))
		case strings.Contains(line, "audio-codec") && name != "":
			if a := audioByCodec(name); a != "" {
				return a
			}
		}
	}
	return ""
}

// dropStale forgets the picture size and range the driver logged before
// the app in front started playing: they belong to an earlier video (a
// 4K file opened a minute before a 1080p one read as 4K). The driver logs
// both once per video start, at most a few seconds after playback starts;
// a pause keeps them. What was playing when MiSalaTV started keeps them too.
func (r *reader) dropStale(o *model.Observation, now float64) {
	active := (o.State == model.StatePlaying || o.State == model.StatePaused) && o.App.ID == r.playApp
	if o.State == model.StatePlaying && !active {
		r.playApp, r.playSince = o.App.ID, now
		if o.Elapsed != nil {
			// noticed late (silent.go): what the driver logged when it
			// really began is this video's
			r.playSince -= o.Elapsed.Seconds()
		}
		if !r.looked {
			r.playSince = 0
		}
	} else if !active {
		r.playApp = ""
	}
	r.looked = true
	// The next episode, with no stop between them, is a video of its own.
	// It started its position ago, however late the app names it; one
	// resumed halfway goes back far enough to drop nothing. The range
	// stays: the driver logs it when the TV changes mode, and two HDR
	// episodes in a row change nothing.
	if title := o.Hint.Title + "\n" + o.Hint.Subtitle; o.Hint.Title != "" && r.playApp != "" {
		if active && r.playTitle != "" && title != r.playTitle && o.Position != nil {
			r.titleSince = now - o.Position.Seconds()
		}
		r.playTitle = title
	}
	if r.playApp == "" {
		r.playTitle, r.titleSince = "", 0
	}
	if r.res != nil && r.res.at < r.sizeSince() {
		r.res = nil
	}
	if r.video != nil && r.videoAt < r.sizeSince() {
		r.video = nil // The Odyssey's 4K record read as the next Prime episode's
	}
	if r.hdr != "" && r.hdrAt < r.playSince-slack {
		r.hdr, r.hdrApp = "", ""
	}
}

// slack is in seconds: the box's clock against this one's, and the poll.
const slack = 20

// sizeSince is the oldest a size can be to belong to the video playing now.
func (r *reader) sizeSince() float64 { return max(r.playSince, r.titleSince) - slack }

// applySound adds the channels and the bitrate to the compressed audio the
// box sends the TV, when they were read while this video played.
func (r *reader) applySound(o *model.Observation, m soundMeter) {
	now := float64(o.At.UnixNano()) / 1e9
	if o.State != model.StatePlaying || o.Video == nil || o.Video.Audio == "" || r.audio == "" ||
		m.at < r.sizeSince()+slack || now-m.at > 60 {
		return
	}
	if m.channels > 0 {
		o.Video.AudioChannels = m.channels
	}
	o.Video.AudioKbps = m.kbps
}

// current is the kernel log's picture without what it logged before this
// video started: an episode in 1440p opened a minute after one in 4K kept
// that 4K, as a session keeps its widest (Infamia, 2026-12-18).
func (r *reader) current(p kernelPic) kernelPic {
	if p.resAt < r.sizeSince() {
		p.width, p.height, p.codec = 0, 0, ""
	}
	if p.hdrAt < r.playSince-slack {
		p.hdr = ""
	}
	return p
}

// applyHDR gives the playing video the range its driver logged when it
// started. The driver logs it once per video, so the range belongs to the app
// that was playing then: another app, or an app with no video of its own on
// record, gets nothing rather than a range left over from earlier.
func (r *reader) applyHDR(o *model.Observation) {
	if o.State != model.StatePlaying || r.hdr == "" {
		return
	}
	if r.hdrApp != "" && r.hdrApp != o.App.ID {
		r.hdr, r.hdrApp = "", ""
		return
	}
	if o.Video == nil {
		return
	}
	r.hdrApp = o.App.ID
	o.Video.HDR = r.hdr
}

// shell runs a command on the box: over ADB, or the outputs MiSalaTV's
// app on the box ran itself (appShell).
type shell interface {
	Shell(cmd string, timeout time.Duration) (string, error)
}

func (r *reader) formats(c shell) {
	if out, err := c.Shell(videoMetricsCmd, 20*time.Second); err == nil {
		for _, d := range parseDecoders(out, r.seenCodecs, !r.codecsRead) {
			v := model.Video{Codec: d.codec, Width: d.width, Height: d.height}
			r.video, r.videoApp, r.videoAt = &v, d.app, float64(time.Now().UnixNano())/1e9
		}
		r.codecsRead = true
	}
	if out, err := c.Shell(`logcat -d -b kernel -v epoch | grep -E 'visible\(|video changed to' | tail -40`, 20*time.Second); err == nil {
		var evs []resEvent
		evs, r.resLast = parseRes(out, r.resLast)
		if len(evs) > 0 {
			e := evs[len(evs)-1]
			r.res, r.resApp = &e, ""
		}
	}
	if out, err := c.Shell(audioCmd, 20*time.Second); err == nil {
		r.audio, r.audioCh = parseAudio(out)
	}
	if out, err := c.Shell(soundCmd, 20*time.Second); err == nil {
		r.sound.read(out, float64(time.Now().UnixNano())/1e9)
	}
	if out, err := c.Shell(audioMetricsCmd, 20*time.Second); err == nil {
		if r.audioByApp == nil {
			r.audioByApp = map[string]string{}
		}
		for app, a := range parseAudioDecoders(out) {
			r.audioByApp[app] = a
		}
	}
	r.liveCodec, r.liveAudio, r.liveApp = "", "", ""
	if app := r.playApp; app != "" && validPkg.MatchString(app) {
		if out, err := c.Shell(CodecCmd(app), 20*time.Second); err == nil {
			r.liveCodec, r.liveAudio, r.liveApp = parseLiveCodec(out), parseLiveAudio(out), app
		}
	}
	if out, err := c.Shell(`logcat -d -b kernel -v epoch | grep -E 'DV: \[|hdmitx_set_drm_pkt: tf=' | tail -20`, 20*time.Second); err == nil {
		var evs []hdrEvent
		evs, r.hdrLast = parseHDR(out, r.hdrLast)
		if len(evs) > 0 {
			e := evs[len(evs)-1]
			r.hdr, r.hdrApp, r.hdrAt = e.format, "", e.at
		}
	}
}

var (
	reResumed  = regexp.MustCompile(` ([\w.]+)/`)
	reState    = regexp.MustCompile(`state=PlaybackState \{state=(?:[A-Z_]+\()?(\d+)`) // "3" up to Android 11, "PLAYING(3)" on 14
	rePosition = regexp.MustCompile(`position=(-?\d+).*?speed=([\d.]+), updated=(\d+)`)
	reActions  = regexp.MustCompile(`, actions=(\d+)`)
	reItem     = regexp.MustCompile(`, active item id=(\d+)`)
	reDesc     = regexp.MustCompile(`description=([^\n]*)`)
	rePackage  = regexp.MustCompile(`package=([\w.]+)`)
	reBlock    = regexp.MustCompile(`\n    (\S)`)
)

// parseState fills an observation from the combined state command's output.
func parseState(out string, o *model.Observation) *posSample {
	return applySnapshot(snapshotOf(out), o)
}

// snapshotOf reads stateCmd's output: wakefulness, the resumed activity,
// uptime and `dumpsys media_session`.
func snapshotOf(out string) Snapshot {
	parts := strings.SplitN(out, "@@", 4)
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	snap := Snapshot{Awake: strings.Contains(parts[0], "Awake")}
	if m := reResumed.FindStringSubmatch(parts[1]); m != nil {
		snap.Front = m[1]
	}
	if f := strings.Fields(parts[2]); len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			snap.UptimeMS = v * 1000 // = elapsedRealtime, the clock "updated" uses
		}
	}
	snap.Sessions = parseSessions(parts[3])
	return snap
}

// applySnapshot fills the observation from the box's state, read over ADB
// or reported by MiSalaTV's own app on the box.
func applySnapshot(snap Snapshot, o *model.Observation) *posSample {
	o.State = model.StateOff
	if !snap.Awake {
		return nil
	}
	o.State = model.StateIdle
	pkg := snap.Front
	if pkg == "" {
		pkg = playingPackage(snap.Sessions)
	}
	if pkg == "" || isSystem(pkg) {
		return nil
	}
	play, title, subtitle, pos, smp := pickSession(snap.Sessions, pkg, snap.UptimeMS)
	name := KnownApps[pkg]
	if name == "" {
		if play == "" {
			return nil // an unknown app with no media session is not a player
		}
		if !validPkg.MatchString(pkg) {
			return nil // not a package name the box would report
		}
		last := pkg[strings.LastIndex(pkg, ".")+1:]
		if last == "" {
			last = pkg // "a." ends in a dot: no last part to name it by
		}
		name = strings.ToUpper(last[:1]) + last[1:]
	}
	o.App = model.App{ID: pkg, Name: name}
	switch play {
	case "playing":
		o.State = model.StatePlaying
	case "paused":
		o.State = model.StatePaused
	}
	// The title the app publishes is also the media id: a new title is
	// new content (see engine.Device.TitleMediaIDs).
	o.MediaID = title
	if title == "" && noPosition[pkg] {
		o.MediaID = playerTags(snap.Sessions, pkg) // a new player is new content
	}
	o.Hint = model.Hint{Title: title, Subtitle: subtitle}
	if numbered[pkg] && title != "" {
		for _, se := range snap.Sessions {
			if se.Package == pkg && se.Title == title && se.Item > 0 {
				o.ContentID = se.Item
			}
		}
	}
	o.Position = pos
	o.Ad = smp != nil && smp.ad
	if smp != nil && smp.length > 0 {
		d := time.Duration(smp.length) * time.Millisecond
		o.Duration = &d // the app's own length of what plays
	}
	return smp
}

// posSample is a playing position as the app published it: base ms at its
// timestamp updated, advancing at speed; at is the box uptime of the read.
// playing is false when the app was paused or buffering.
type posSample struct {
	base, speed, updated, at float64
	length                   float64 // the title's, ms; 0 unknown
	playing                  bool
	ad                       bool // an ad break: "playing", not moving, no seeking
}

// rebase fixes the position of apps whose timestamp runs on another clock.
// A playing position is extrapolated from the moment the app published it
// ("updated", meant to be elapsed time since boot, which counts the time the
// box slept). YouTube stamps it with a clock that skips sleep: after the box
// had slept 72 min, "0:04 at updated" read as 76 min into a film five
// minutes in (Meet Me Where I Am, 2026-12-01, marked watched by mistake).
//
// The app publishes a new state on every play, pause, seek and new video, and
// MiSalaTV reads within seconds, so when the timestamp changes between two
// reads, the read time minus the timestamp is that app's clock skew. Below a
// minute it is just the polling delay. The first read after a restart has no
// change to learn from: an old stamp may be skewed, so the position is
// marked unsure (shown, not counted as watched) until the app publishes again.
func (r *reader) rebase(o *model.Observation, s *posSample) {
	if s == nil || !s.playing || o.App.ID == "" {
		delete(r.clocks, o.App.ID) // a pause ends the old clock: what plays next publishes its own
		return
	}
	if r.stamp == nil {
		r.stamp, r.skew = map[string]float64{}, map[string]float64{}
	}
	app := o.App.ID
	if last, ok := r.stamp[app]; ok && last != s.updated {
		r.skew[app] = 0
		if d := s.at - s.updated; d > 60_000 {
			r.skew[app] = d
		}
	}
	r.stamp[app] = s.updated
	k, learned := r.skew[app]
	if !learned && s.at-s.updated > 60_000 {
		o.PositionUnsure = true
	}
	if k > 0 {
		d := time.Duration(s.base+math.Max(0, s.at-s.updated-k)*s.speed) * time.Millisecond
		o.Position = &d
	}
	r.reanchor(o, s)
}

// stuckAt is where an app's player stands still while it says it plays.
type stuckAt struct {
	app, title string
	base, from float64 // the place, and the box uptime it was first read there
}

// stuckFor is how long a player may load at one place before it is paused.
const stuckFor = 30_000

// dropStuck: a player left loading, or "playing" at speed 0, is not playing.
// YouTube on the phone, put aside 36 s into a video, went on saying so for
// 14 min, all counted as watched (2026-12-22). Ads hold the place too, and
// an app that gives no place (0, -1) says nothing by it.
func (r *reader) dropStuck(o *model.Observation, s *posSample) {
	if s == nil || o.State != model.StatePlaying || s.ad || s.base <= 0 || (s.playing && s.speed != 0) {
		r.stuck = stuckAt{}
		return
	}
	if k := r.stuck; k.app != o.App.ID || k.title != o.Hint.Title || k.base != s.base || s.at < k.from {
		r.stuck = stuckAt{app: o.App.ID, title: o.Hint.Title, base: s.base, from: s.at}
	}
	if s.at-r.stuck.from >= stuckFor {
		o.State = model.StatePaused
	}
}

// titleClock follows one app's playing clock from read to read.
type titleClock struct {
	title   string
	updated float64 // the stamp last read
	at      float64 // box uptime of that read
	base    float64 // the position published at that stamp
	raw     float64 // the same, brought up to the read
	free    float64 // the same, had Android not stopped it at the title's length
	since   float64 // box uptime where the title changed on the old clock; 0 = it did not
	lost    bool    // at the title's end since the first read: the real place is unknown
}

// clockSlack is how far past the expected place a position can be and still
// be the old clock's: it stops at a title's length between two reads.
const clockSlack = 10_000

// reanchor: Tubi autoplays the next episode publishing only the new title,
// not a new playing state, so the old one's clock runs on: 5:06 stamped
// when Intervention 3x8 started read as 58 min into 3x9 (2026-12-03). A
// title that changes while the old clock runs on starts at 0 there.
//
// Over ADB the old clock shows in its unchanged stamp. MiSalaTV's app on the
// box cannot see that: Android brings the position up to now for it (a new
// stamp every read) and stops it at the title's length, so 3x15 sat at 100 %
// (2026-12-14). There the old clock is a position that just goes on from the
// last one, or one held at the length.
func (r *reader) reanchor(o *model.Observation, s *posSample) {
	if o.Position == nil {
		return
	}
	if r.clocks == nil {
		r.clocks = map[string]*titleClock{}
	}
	app, title := o.App.ID, o.Hint.Title
	raw := float64(*o.Position) / float64(time.Millisecond)
	atEnd := s.length > 0 && s.speed > 0 && raw >= s.length
	c := r.clocks[app]
	if c != nil && s.updated != c.updated && s.at-c.at > 60_000 {
		c = nil // not read for a while: no telling what happened in between
	}
	if c == nil {
		c = &titleClock{title: title, free: raw, lost: atEnd}
		r.clocks[app] = c
	} else {
		moved := c.free + math.Max(0, s.at-c.at)*s.speed
		held := atEnd || (s.speed > 0 && s.at > c.at && s.updated != c.updated && s.base == c.base)
		old := s.updated == c.updated || (held && raw <= moved+clockSlack) ||
			(raw >= c.raw && raw <= moved+clockSlack)
		switch {
		case !old:
			c.since = 0 // a new state: its position is the title's own
		case title != "" && c.title != "" && title != c.title:
			c.since = s.at
		}
		c.free = raw
		if old && held {
			c.free = moved
		}
		c.lost = c.lost && atEnd && c.since == 0
		if title != "" {
			c.title = title
		}
	}
	c.updated, c.at, c.base, c.raw = s.updated, s.at, s.base, raw
	switch {
	case c.since > 0:
		d := time.Duration(math.Max(0, s.at-c.since)*s.speed) * time.Millisecond
		o.Position = &d
	case c.lost:
		d := time.Duration(s.length) * time.Millisecond
		o.Position, o.HeldAt = nil, &d // the engine goes on from the last place it knew
	}
}

func isSystem(pkg string) bool {
	// Amazon's own on a Fire TV (the home screen with its trailers, the
	// store, Alexa, Music), but its video apps and the channels it wraps
	if strings.HasPrefix(pkg, "com.amazon.") && KnownApps[pkg] == "" && !strings.HasPrefix(pkg, "com.amazon.webapps.") {
		return true
	}
	for _, p := range systemPackages {
		if strings.HasPrefix(pkg, p) {
			return true
		}
	}
	return false
}

// parseMediaSession finds the package's media session in `dumpsys
// media_session`: playing wins over paused or buffering.
func parseMediaSession(sessions, pkg string, uptimeMS float64) (play, title, subtitle string, pos *time.Duration, smp *posSample) {
	return pickSession(parseSessions(sessions), pkg, uptimeMS)
}

// parseSessions reads the sessions in `dumpsys media_session`.
func parseSessions(sessions string) []Session {
	var out []Session
	// Sessions are blocks indented by four spaces.
	blocks := reBlock.ReplaceAllString(sessions, "\n\x00$1")
	for _, block := range strings.Split(blocks, "\n\x00") {
		m := rePackage.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		se := Session{Package: m[1], Position: -1, Actions: -1}
		if m := reState.FindStringSubmatch(block); m != nil {
			se.State, _ = strconv.Atoi(m[1])
		}
		if m := rePosition.FindStringSubmatch(block); m != nil {
			se.Position, _ = strconv.ParseFloat(m[1], 64)
			se.Speed, _ = strconv.ParseFloat(m[2], 64)
			se.Updated, _ = strconv.ParseFloat(m[3], 64)
		}
		if a := reActions.FindStringSubmatch(block); a != nil {
			se.Actions, _ = strconv.ParseInt(a[1], 10, 64)
		}
		if m := reItem.FindStringSubmatch(block); m != nil {
			se.Item, _ = strconv.ParseInt(m[1], 10, 64)
		}
		if m := reDesc.FindStringSubmatch(block); m != nil {
			se.Title, se.Subtitle = splitDescription(m[1])
		}
		out = append(out, se)
	}
	return out
}

// playingPackage is the app with a playing session, else a paused one: the
// app in front when the platform does not say.
func playingPackage(sessions []Session) string {
	pkg := ""
	for _, se := range sessions {
		switch {
		case se.State == 3 && !isSystem(se.Package):
			return se.Package
		case pkg == "" && (se.State == 2 || se.State == 6) && !isSystem(se.Package):
			pkg = se.Package
		}
	}
	return pkg
}

// noPosition: apps whose published position is not the title's. Prime
// Video's phone app publishes -1, now and then a few ms or seconds from
// some piece of its player (16 ms, 1 s, 2 s into an 85 min film,
// 2026-12-10); its TV app's positions are real.
var noPosition = map[string]bool{"com.amazon.avod.thirdpartyclient": true}

// numbered: apps that publish the service's own number for what plays, as
// the active item of their queue (others count their queue there).
var numbered = map[string]bool{"com.tubitv": true}

// playerTags names the package's player sessions by their tags: Prime's
// phone app publishes no title, and opens a new "UIPlayer…_<id>" session
// for each playback.
func playerTags(sessions []Session, pkg string) string {
	var tags []string
	for _, se := range sessions {
		if se.Package == pkg && strings.Contains(se.Tag, "Player") && !strings.HasSuffix(se.Tag, "_1") {
			tags = append(tags, se.Tag)
		}
	}
	sort.Strings(tags)
	if len(tags) == 0 {
		return ""
	}
	return "player:" + strings.Join(tags, ",")
}

// pickSession finds the package's session: playing wins over paused or
// buffering.
func pickSession(sessions []Session, pkg string, uptimeMS float64) (play, title, subtitle string, pos *time.Duration, smp *posSample) {
	for _, se := range sessions {
		if se.Package != pkg {
			continue
		}
		code := se.State
		// 3 playing, 6 buffering, 2 paused
		if !(code == 3 || (play == "" && (code == 2 || code == 6))) {
			continue
		}
		play = "paused"
		if code == 3 || code == 6 {
			play = "playing"
		}
		pos, smp = nil, nil
		if p := se.Position; p >= 0 && !noPosition[pkg] {
			smp = &posSample{base: p, speed: se.Speed, updated: se.Updated, at: uptimeMS, length: se.Duration, playing: code == 3}
			// Prime's ad breaks: still "playing", at speed 0, and the
			// actions lose seeking (SEEK_TO, 256) until the episode is back.
			if code == 3 && se.Speed == 0 && se.Actions >= 0 {
				smp.ad = se.Actions&256 == 0
			}
			// sampled at `updated`: advance to now while playing
			if code == 3 && uptimeMS > se.Updated {
				p += (uptimeMS - se.Updated) * se.Speed
			}
			d := time.Duration(p) * time.Millisecond
			pos = &d
		}
		title, subtitle = se.Title, se.Subtitle
		if isAppName(title) {
			title, subtitle = "", "" // Prime Video says only "PrimeVideo"
		}
	}
	return
}

var (
	mimeNames = map[string]string{"video/av01": "AV1", "video/hevc": "HEVC", "video/avc": "H.264",
		"video/x-vnd.on2.vp9": "VP9", "video/dolby-vision": "Dolby Vision", "video/mpeg2": "MPEG-2"}
	reCodecField = regexp.MustCompile(`android\.media\.mediacodec\.([\w-]+)=([^,)]+)`)
	reCodecApp   = regexp.MustCompile(`\((\S+), \d+, \d+\)`)
	reHDR        = regexp.MustCompile(`^\s*(\d+\.\d+).*DV: \[[^,]*,[^,]*,\s*\d+,\s*([A-Za-z0-9+]+)`)
	reDRM        = regexp.MustCompile(`^\s*(\d+\.\d+).*hdmitx_set_drm_pkt: tf=(\d+),`)
	// drmTF names the HDMI transfer function (CTA-861): 16 = PQ, 18 = HLG.
	drmTF = map[string]string{"16": "HDR10", "18": "HLG"}
)

type decoder struct {
	app           string
	codec         string
	width, height int
}

// parseDecoders reads new video decoder records from media.metrics (Android
// logs one when an app releases a decoder). The first read only marks what
// is already there.
func parseDecoders(out string, seen map[string]bool, first bool) []decoder {
	var res []decoder
	for _, line := range strings.Split(out, "\n") {
		key := strings.TrimSpace(strings.SplitN(line, ":", 2)[0])
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		f := map[string]string{}
		for _, m := range reCodecField.FindAllStringSubmatch(line, -1) {
			f[m[1]] = strings.TrimSpace(strings.TrimRight(m[2], " }"))
		}
		app := reCodecApp.FindStringSubmatch(line)
		if first || f["encoder"] == "1" || app == nil || f["height"] == "" {
			continue
		}
		mime := f["mime"]
		codec := mimeNames[mime]
		if codec == "" {
			codec = strings.ToUpper(mime[strings.LastIndex(mime, "/")+1:])
		}
		w, _ := strconv.Atoi(f["width"])
		h, _ := strconv.Atoi(f["height"])
		res = append(res, decoder{app: app[1], codec: codec, width: w, height: h})
	}
	return res
}

var (
	reResCodec   = regexp.MustCompile(`^\s*(\d+\.\d+).*\]\s+(\w+) video changed to`)
	reResSize    = regexp.MustCompile(`^\s*(\d+\.\d+).*visible\((\d+) x (\d+)\)`)
	kernelCodecs = map[string]string{"hevc": "HEVC", "h265": "HEVC", "av1": "AV1", "vp9": "VP9",
		"h264": "H.264", "avc": "H.264", "mpeg2": "MPEG-2", "dv": "Dolby Vision"}
)

type resEvent struct {
	at            float64
	codec         string // "" when the driver did not name it just before
	width, height int
}

// parseRes reads live picture sizes from the Amlogic video driver: it logs
// `Parse from ucode, visible(W x H)` when a stream starts and every time
// adaptive streaming switches quality (HBO goes 576p -> 1080p -> 4K in
// seconds), while media.metrics only has a record once the decoder is released.
func parseRes(out string, last float64) ([]resEvent, float64) {
	var res []resEvent
	codec, codecAt := "", 0.0
	for _, line := range strings.Split(out, "\n") {
		if m := reResCodec.FindStringSubmatch(line); m != nil {
			codecAt, _ = strconv.ParseFloat(m[1], 64)
			codec = kernelCodecs[strings.ToLower(m[2])]
			continue
		}
		m := reResSize.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		at, _ := strconv.ParseFloat(m[1], 64)
		w, _ := strconv.Atoi(m[2])
		h, _ := strconv.Atoi(m[3])
		if at <= last || w < 320 {
			continue
		}
		last = at
		e := resEvent{at: at, width: w, height: h}
		if at-codecAt < 15 {
			e.codec = codec
		}
		res = append(res, e)
	}
	return res, last
}

type hdrEvent struct {
	at     float64
	format string // SDR, HDR10, HLG, DV
}

// parseHDR reads the content's dynamic range from the Amlogic video driver
// (`DV: [..]` in the kernel log, once per video start): the source format,
// unlike the HDMI output, which the box keeps in HDR. Android 14 no longer
// logs that line but switches the HDMI output with the content, so there
// the HDMI packet's transfer function (`hdmitx_set_drm_pkt: tf=16`) says
// it; it's read only when no `DV:` line is there.
func parseHDR(out string, last float64) ([]hdrEvent, float64) {
	var res []hdrEvent
	re, drm := reHDR, !strings.Contains(out, "DV: [")
	if drm {
		re = reDRM
	}
	for _, line := range strings.Split(out, "\n") {
		m := re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		at, _ := strconv.ParseFloat(m[1], 64)
		if at <= last {
			continue
		}
		last = at
		f := strings.ToUpper(m[2])
		if drm {
			if f = drmTF[m[2]]; f == "" {
				f = "SDR"
			}
		}
		res = append(res, hdrEvent{at: at, format: f})
	}
	return res, last
}

// audioFor is the audio of the app in front: the passthrough format when
// the box sends one, else what that app last decoded itself.
func (r *reader) audioFor(app string) (string, int) {
	if r.audio != "" {
		return r.audio, r.audioCh
	}
	if r.liveAudio != "" && r.liveApp == app {
		// the decoder it holds open now: an app that decodes its own audio
		// (CBC Gem's AAC) logs it only when playback ends
		return r.liveAudio, 0
	}
	return r.audioByApp[app], 0
}

// audioCmd lists the box's outputs with their tracks. A passthrough output
// (OFFLOAD/DIRECT) with an active track sends compressed audio straight to
// the TV; one left open with no tracks (HBO's after you switch to YouTube)
// plays nothing. The box never says the bitrate.
//
// The channels come from the output's effect buffer (its channel mask,
// 0x3f = 5.1), filled once the box decodes the stream for the TV.
// The commands quality is read with. MiSalaTV's app on the box runs the
// same ones when it holds the DUMP permission (its Quality.kt; a test
// checks they match), all but the kernel log: since Android 13 an app
// reading the log asks the user every time.
const (
	videoMetricsCmd = "dumpsys media.metrics | grep 'mediacodec.height' | grep 'mime=video' | tail -15" + metricsTrim
	audioMetricsCmd = "dumpsys media.metrics | grep 'mode=audio' | tail -20" + metricsTrim
	// metricsTrim keeps of each decoder record the fields the parsers read
	// (a record has some 60: 70 KB a read, 3 KB trimmed).
	metricsTrim = ` | sed -E 's/android\.media\.mediacodec\.(encoder|height|width|mime|mode|codec)=/K~\1=/g; ` +
		`s/android\.media\.mediacodec\.[a-zA-Z0-9_.-]+=[^,)]*(, )?//g; s/K~/android.media.mediacodec./g'`
	// SurfaceCmd lists the video layers on screen (SurfaceView, about 2
	// KB): the app's says the picture's size and its range (dataspace
	// BT2020_ITU_PQ is HDR10).
	SurfaceCmd = `dumpsys SurfaceFlinger | awk '/^\* Layer/{v=/SurfaceView\[/} v&&/^\* Layer|geomContentCrop|dataspace=/'`
)

// CodecCmd reads the decoders app holds open now: its processes' ids,
// then the decoders by process. The ids come from pidof and from the
// owner of its media session: since Android 10 an app sees no other app's
// processes, so pidof gives MiSalaTV's app nothing.
func CodecCmd(app string) string {
	return "{ pidof " + app + "; dumpsys media_session | awk '/ownerPid=/{p=$1} /package=" + app +
		`$/{sub(/ownerPid=/,"",p); sub(/,/,"",p); print p}'; } | sort -u; echo @@; dumpsys media.resource_manager | grep -E 'Pid:|Name:|-codec'`
}

const audioCmd = `dumpsys media.audio_flinger | grep -E "Output thread|Standby: |HAL format: |Tracks|\(AUDIO_FORMAT_PCM_FLOAT\)"`

var (
	reAudioThread = regexp.MustCompile(`type \d+ \((OFFLOAD|DIRECT)\)`)
	reAnyThread   = regexp.MustCompile(`Output thread `)
	reAudioFormat = regexp.MustCompile(`HAL format: \S+ \(AUDIO_FORMAT_(\w+)\)`)
	reActive      = regexp.MustCompile(`(\d+) Tracks of which (\d+) are active`)
	reBufMask     = regexp.MustCompile(`0x[0-9a-f]+\s+\d+\s+\d+\s+([0-9a-f]{8})\s+\d+ \(AUDIO_FORMAT_PCM_FLOAT\)`)
	audioNames    = map[string]string{"E_AC3": "Dolby Digital+", "E_AC3_JOC": "Dolby Atmos", "AC3": "Dolby Digital",
		"AC4": "Dolby AC-4", "DOLBY_TRUEHD": "Dolby TrueHD", "MAT": "Dolby Atmos", "DTS": "DTS", "DTS_HD": "DTS-HD"}
	audioMimes = map[string]string{"audio/opus": "Opus", "audio/mp4a-latm": "AAC", "audio/eac3": "Dolby Digital+",
		"audio/ac3": "Dolby Digital", "audio/eac3-joc": "Dolby Atmos", "audio/vorbis": "Vorbis", "audio/mpeg": "MP3",
		"audio/flac": "FLAC", "audio/ac4": "Dolby AC-4"}
)

// parseAudio names the compressed format of the passthrough output that has
// an active track, with its channels when the box says (0 = unknown), or
// "" when none plays.
func parseAudio(out string) (string, int) {
	for _, block := range reAnyThread.Split(out, -1)[1:] {
		if !reAudioThread.MatchString(block) || !strings.Contains(block, "Standby: no") {
			continue
		}
		if m := reActive.FindStringSubmatch(block); m == nil || m[2] == "0" {
			continue
		}
		if m := reAudioFormat.FindStringSubmatch(block); m != nil {
			if n, ok := audioNames[m[1]]; ok {
				ch := 0
				if b := reBufMask.FindStringSubmatch(block); b != nil {
					if mask, err := strconv.ParseUint(b[1], 16, 32); err == nil {
						ch = bits.OnesCount64(mask)
					}
				}
				return n, ch
			}
		}
	}
	return "", 0
}

// audioByCodec names the format of a decoder by its name
// ("c2.android.aac.decoder", "OMX.amlogic.audio.decoder.eac3"); "" for
// raw (passthrough) and names it doesn't know.
func audioByCodec(codec string) string {
	c := strings.ToLower(codec)
	for _, k := range []struct{ part, name string }{
		{"raw", ""}, {"eac3_joc", "Dolby Atmos"}, {"eac3", "Dolby Digital+"}, {"ac3", "Dolby Digital"}, {"ac4", "Dolby AC-4"},
		{"aac", "AAC"}, {"opus", "Opus"}, {"vorbis", "Vorbis"}, {"flac", "FLAC"}, {"mp3", "MP3"},
	} {
		if strings.Contains(c, k.part) {
			return k.name
		}
	}
	return ""
}

// parseAudioDecoders reads the audio decoders apps released (media.metrics
// logs one per playback), the last per app. "audio/raw" is passthrough:
// the format is the output's, not a decoder's.
func parseAudioDecoders(out string) map[string]string {
	res := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		f := map[string]string{}
		for _, m := range reCodecField.FindAllStringSubmatch(line, -1) {
			f[m[1]] = strings.TrimSpace(strings.TrimRight(m[2], " }"))
		}
		app := reCodecApp.FindStringSubmatch(line)
		if app == nil || f["encoder"] == "1" || f["mode"] != "audio" {
			continue
		}
		if n, ok := audioMimes[f["mime"]]; ok {
			res[app[1]] = n
		} else if n := audioByCodec(f["codec"]); f["mime"] == "" && n != "" {
			res[app[1]] = n // Prime's lines name the decoder and not the mime
		}
	}
	return res
}

// splitDescription reads Android's MediaDescription, printed as
// "title, subtitle, description" with no quoting, so a comma in any field
// looks like a separator. A field that is exactly "null" is a sure
// boundary:
//   - the description is null (HBO): everything before is title and
//     subtitle, and the extra pieces go to the title, since show names
//     rarely have commas ("One Child in Heaven, One in Jail, Evil Lives
//     Here: My Child the Killer, null");
//   - the subtitle is null (Tubi): the title is everything before it, and
//     the rest is the synopsis ("S03:E05 - Trent, null, Trent, 33 is a
//     four-star chef…");
//   - no null: the description is prose, which has commas far more often
//     than names, so title and subtitle are the first two pieces.
//
// Auto-identification tries the other splits when this one finds nothing.
// isAppName: the "title" is only an app's own name, not what plays.
func isAppName(t string) bool {
	k := strings.ToLower(strings.ReplaceAll(t, " ", ""))
	for _, n := range KnownApps {
		if k != "" && k == strings.ToLower(strings.ReplaceAll(n, " ", "")) {
			return true
		}
	}
	return false
}

func splitDescription(s string) (title, subtitle string) {
	clean := func(x string) string {
		if x = strings.TrimSpace(x); x == "null" {
			return ""
		}
		return x
	}
	f := strings.Split(s, ", ")
	if len(f) > 3 {
		switch null := slices.Index(f[1:], "null") + 1; {
		case f[len(f)-1] == "null":
			f = f[:len(f)-1]
			f = []string{strings.Join(f[:len(f)-1], ", "), f[len(f)-1]}
		case null > 0:
			f = []string{strings.Join(f[:null], ", "), ""}
		}
	}
	title = clean(f[0])
	if len(f) > 1 {
		subtitle = clean(f[1])
	}
	return title, subtitle
}
