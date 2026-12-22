package androidtv

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Prime Video's TV app can lose its media session: after the trailer before a
// film, the session stayed at "none" (0) while An Honest Liar played, sound
// and picture (2026-12-22). What the box itself says then: the app is in
// front, holds a decoder for protected video, and has a sound track going.
// The previews apps play while you browse are not protected.

// silentApp is the app that may be playing without saying so: a known one
// whose session is at "none" while no other app plays or is paused.
func silentApp(s Snapshot) string {
	if !s.Awake || playingPackage(s.Sessions) != "" {
		return ""
	}
	for _, se := range s.Sessions {
		if se.State == 0 && KnownApps[se.Package] != "" && !isSystem(se.Package) && !noPosition[se.Package] &&
			(s.Front == "" || s.Front == se.Package) {
			return se.Package
		}
	}
	return ""
}

// silentCmd asks the box about app: the app in front, the sound tracks going,
// and the decoders app holds (CodecCmd).
func silentCmd(app string) string {
	return "dumpsys activity activities | grep -m1 ResumedActivity; echo @@; " +
		"dumpsys audio | grep 'state:started'; " +
		"dumpsys media.audio_flinger | grep -E '^ .*[0-9]+ +yes +[0-9]+ '; " + adLogCmd[app] + "echo @@; " + CodecCmd(app)
}

// ADB looks at a silent app this often, and a look stands for this long.
const (
	silentEvery = 5 * time.Second
	silentFor   = 15 * time.Second
)

// silentPlay is what silentCmd said of an app.
type silentPlay struct {
	app          string
	state        model.PlayState // idle, playing or paused
	codec, audio string
	elapsed      time.Duration // sound played by its track, pauses out; 0 unknown
	at           time.Time
	ads          []adBreak // since its track began; the last may be going
	inAd         bool
}

// Prime's player logs a line as each piece of a stream starts, an ad or the
// title going on; the one that enters or leaves a break comes with a line of
// the pause screen's too. Seen on a break of five ads (2026-12-22). Sound
// and picture say nothing: the ads play in the same track and decoder.
var adLogCmd = map[string]string{
	"com.amazon.amazonvideo.livingroom": `echo "adnow $(date +%s)"; logcat -d -v epoch -s MML SCRIPT | grep -E 'playbackSpeed|updateSOSUrlFromPauseBehavior'; `,
}

var (
	reAdNow  = regexp.MustCompile(`(?m)^adnow (\d+)`)
	reAdLine = regexp.MustCompile(`(?m)^\s*(\d+\.\d+)\s+(\d+)\s.*(playbackSpeed|updateSOSUrlFromPauseBehavior)`)
)

const (
	adPair = 2.0   // the two lines of a break's edge come this close (seconds)
	adMax  = 150.0 // no single ad is longer: past it, the break ended before
)

// adBreak is a stretch of ads, in seconds of the box's clock.
type adBreak struct{ from, to float64 }

// readAdLog finds the breaks in the log of the app's processes, and whether one
// is going on. now is the box's clock, 0 when it was not asked.
func readAdLog(out string, pids []string) (ads []adBreak, inAd bool, now float64) {
	m := reAdNow.FindStringSubmatch(out)
	if m == nil {
		return nil, false, 0
	}
	now, _ = strconv.ParseFloat(m[1], 64)
	var starts, edges []float64
	for _, l := range reAdLine.FindAllStringSubmatch(out, -1) {
		if !slices.Contains(pids, l[2]) {
			continue
		}
		at, _ := strconv.ParseFloat(l[1], 64)
		if l[3] != "playbackSpeed" {
			edges = append(edges, at)
		} else if len(starts) == 0 || at-starts[len(starts)-1] > adPair {
			starts = append(starts, at)
		}
	}
	var from, last float64 // the break going on, and its last piece
	for _, at := range starts {
		if from > 0 && at-last > adMax { // its end was not logged
			if last > from {
				ads = append(ads, adBreak{from, last})
			}
			from = 0
		}
		edge := slices.ContainsFunc(edges, func(e float64) bool { return e-at < adPair && at-e < adPair })
		switch {
		case from == 0: // or inside a break whose beginning the box forgot
			from = at
		case from > 0 && edge:
			ads = append(ads, adBreak{from, at})
			from = 0
		}
		last = at
	}
	if from > 0 {
		if now-last <= adMax {
			return append(ads, adBreak{from, max(now, from)}), true, now
		}
		if last > from {
			ads = append(ads, adBreak{from, last})
		}
	}
	return ads, false, now
}

// addAds joins the breaks the log says now with those seen before of the same
// track: the box keeps only minutes of its log.
func (p *silentPlay) addAds(out string, was silentPlay) {
	if p.state != model.StatePlaying {
		if p.state == model.StatePaused {
			p.ads = was.ads
		}
		return
	}
	parts := strings.SplitN(out, "@@", 3)
	pids, _, _ := strings.Cut(parts[2], "@@")
	ads, inAd, now := readAdLog(parts[1], strings.Fields(pids))
	if now == 0 {
		return
	}
	p.inAd = inAd
	began := now - p.elapsed.Seconds() - adPair
	if was.app == p.app && was.elapsed <= p.elapsed {
		p.ads = slices.Clone(was.ads)
		if was.inAd && len(ads) == 0 && len(p.ads) > 0 {
			p.ads = p.ads[:len(p.ads)-1] // it was no break
		}
	}
	for _, a := range ads {
		i := slices.IndexFunc(p.ads, func(b adBreak) bool { return a.from < b.to+adPair && b.from < a.to+adPair })
		switch {
		case i < 0 && a.from >= began:
			p.ads = append(p.ads, a)
		case i < 0:
		case !was.inAd && a.from > p.ads[i].to-adPair:
			p.inAd = false // the end of that one, all that is left of it in the log
		default:
			p.ads[i] = adBreak{min(a.from, p.ads[i].from), a.to}
		}
	}
}

var reTrack = regexp.MustCompile(`u/pid:\d+/(\d+) state:started .*usage=USAGE_(?:MEDIA|UNKNOWN)\b`)

// reFrames is a track going in audio_flinger: its process, rate and the
// frames played (hex) since it was opened.
var reFrames = regexp.MustCompile(`(?m)\byes\s+(\d+)\s+\d+\s+\d+\s+\w\s+0x[0-9a-fA-F]+\s+[0-9a-fA-F]{8}\s+[0-9a-fA-F]{8}\s+(\d{4,6})\s.*?\s([0-9A-F]{8})\s+\d+\s`)

// trackPlayed is how long the longest-going track of the processes has played.
func trackPlayed(out string, pids []string) time.Duration {
	var most time.Duration
	for _, m := range reFrames.FindAllStringSubmatch(out, -1) {
		if !slices.Contains(pids, m[1]) {
			continue
		}
		rate, _ := strconv.ParseInt(m[2], 10, 64)
		frames, err := strconv.ParseInt(m[3], 16, 64)
		if err == nil && rate > 0 {
			most = max(most, time.Duration(frames/rate)*time.Second)
		}
	}
	return most
}

// parseSilent reads silentCmd's output. A protected decoder with no sound is
// a pause only when the app was already playing: a player may open it early.
func parseSilent(out, app string, was model.PlayState) silentPlay {
	p := silentPlay{app: app, state: model.StateIdle}
	parts := strings.SplitN(out, "@@", 3)
	if len(parts) < 3 || !strings.Contains(parts[0], " "+app+"/") || !protectedVideo(parts[2]) {
		return p
	}
	p.codec, p.audio = parseLiveCodec(parts[2]), parseLiveAudio(parts[2])
	pids, _, _ := strings.Cut(parts[2], "@@")
	for _, m := range reTrack.FindAllStringSubmatch(parts[1], -1) {
		if slices.Contains(strings.Fields(pids), m[1]) {
			p.state = model.StatePlaying
			p.elapsed = trackPlayed(parts[1], strings.Fields(pids))
			return p
		}
	}
	if was == model.StatePlaying || was == model.StatePaused {
		p.state = model.StatePaused
	}
	return p
}

// protectedVideo says the app's processes hold a decoder for protected video
// (CodecCmd's output).
func protectedVideo(out string) bool {
	head, tail, _ := strings.Cut(out, "@@")
	pids, in := strings.Fields(head), false
	for _, line := range strings.Split(tail, "\n") {
		line = strings.TrimSpace(line)
		if pid, ok := strings.CutPrefix(line, "Pid:"); ok {
			in = slices.Contains(pids, strings.TrimSpace(pid))
		} else if in && strings.HasPrefix(line, "secure-codec/video-codec") {
			return true
		}
	}
	return false
}

// apply makes an idle observation the app's playback. It has no position:
// what counts is the time it plays, and the place shown is an estimate.
func (p silentPlay) apply(o *model.Observation) {
	if o.State != model.StateIdle || (p.state != model.StatePlaying && p.state != model.StatePaused) {
		return
	}
	o.State, o.App = p.state, model.App{ID: p.app, Name: KnownApps[p.app]}
	elapsed := p.elapsed
	o.Elapsed, o.Ad = &elapsed, p.inAd
	for _, a := range p.ads {
		o.AdTime += time.Duration((a.to - a.from) * float64(time.Second))
	}
	if p.codec != "" || p.audio != "" {
		o.Video = &model.Video{Codec: p.codec, Audio: p.audio}
	}
}

// readSilent looks at an app that may play without saying so (over ADB, with
// no MiSalaTV app on the box).
func (r *reader) readSilent(c shell, snap Snapshot, o *model.Observation) {
	app := silentApp(snap)
	if app == "" || o.State != model.StateIdle {
		r.silent = silentPlay{}
		return
	}
	if now := time.Now(); r.silent.app != app || now.Sub(r.silent.at) >= silentEvery {
		out, err := c.Shell(silentCmd(app), 20*time.Second)
		if err != nil {
			return
		}
		was := r.silent
		if was.app != app {
			was = silentPlay{state: model.StateIdle}
		}
		r.silent = parseSilent(out, app, was.state)
		r.silent.addAds(out, was)
		r.silent.at = now
	}
	r.silent.apply(o)
}
