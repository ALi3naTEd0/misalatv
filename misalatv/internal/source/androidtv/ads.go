package androidtv

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Tubi publishes one playing state as a title starts and none for its ads, so
// its clock runs on through every break: a 44 min episode read 55 min in
// (2026-12-15). The ads play in the title's own player, which stops the sound
// for some 50 ms as a break begins and again as it ends (04:37:37.774 and
// 04:39:08.212 on 2026-12-22, three ads of 30 s). Android keeps those stops,
// with their time, in its log of players; reading it takes ADB.
var splicedApps = map[string]bool{"com.tubitv": true}

const (
	adBlip      = 1000.0          // ms: a stop this short is the player's own, not a pause
	adBreakMin  = 5000.0          // ms: two stops closer than this are no break
	adBreakMax  = 6 * 60_000.0    // ms: nor two farther apart: the first was something else
	adSettle    = 3000.0          // ms: a new state (a seek) stops the sound too
	adFirstLook = 30_000.0        // ms: how long to wait for the first look
	adLookGap   = 5 * time.Second // between looks
)

// adLook is what the box said of a spliced app: the state it really
// published, and when its sound blinked since. Times are ms of box uptime.
type adLook struct {
	app, title           string
	item                 int64 // the service's number for it, 0 unknown
	base, speed, updated float64
	up                   float64 // when it was read
	blips                []float64
}

// splicedApp is the app playing, if its ads are to be taken out.
func splicedApp(s Snapshot) string {
	if app := playingPackage(s.Sessions); s.Awake && splicedApps[app] {
		return app
	}
	return ""
}

const adLookCmd = `date '+%m-%d %H:%M:%S:%N'; cat /proc/uptime; echo @@; dumpsys media_session; echo @@; dumpsys audio | grep -E 'u/pid:|event:(started|paused)'`

var (
	rePlayerOf    = regexp.MustCompile(`piid:(\d+) .*u/pid:\d+/(\d+) state:`)
	rePlayerEvent = regexp.MustCompile(`(?m)^\s*(\d\d-\d\d \d\d:\d\d:\d\d:\d{3}) player piid:(\d+) event:(started|paused)`)
	reOwner       = regexp.MustCompile(`ownerPid=(\d+)`)
)

// boxClock reads "12-22 04:37:37:774", in ms (of a leap year: 02-29 exists).
func boxClock(s string) (float64, bool) {
	if len(s) < 18 {
		return 0, false
	}
	t, err := time.Parse("2006-01-02 15:04:05.000", "2024-"+s[:14]+"."+s[15:18])
	return float64(t.UnixMilli()), err == nil
}

// parseAdLook reads adLookCmd's output; ok is false unless app plays.
func parseAdLook(out, app string) (l adLook, ok bool) {
	parts := strings.SplitN(out, "@@", 3)
	if len(parts) < 3 {
		return l, false
	}
	head := strings.Split(strings.TrimSpace(parts[0]), "\n")
	if len(head) < 2 {
		return l, false
	}
	now, okNow := boxClock(strings.TrimSpace(head[0]))
	up, err := strconv.ParseFloat(strings.SplitN(strings.TrimSpace(head[1]), " ", 2)[0], 64)
	if !okNow || err != nil {
		return l, false
	}
	l = adLook{app: app, up: up * 1000}
	for _, s := range parseSessions(parts[1]) {
		if s.Package == app && s.State == 3 && s.Position >= 0 {
			l.title, l.base, l.speed, l.updated, ok = s.Title, s.Position, s.Speed, s.Updated, true
			l.item = s.Item
			break
		}
	}
	if !ok {
		return l, false
	}
	pid := ""
	for _, b := range strings.Split(reBlock.ReplaceAllString(parts[1], "\n\x00$1"), "\n\x00") {
		if m := rePackage.FindStringSubmatch(b); m != nil && m[1] == app {
			if m := reOwner.FindStringSubmatch(b); m != nil {
				pid = m[1]
			}
			break
		}
	}
	var players []string
	for _, m := range rePlayerOf.FindAllStringSubmatch(parts[2], -1) {
		if m[2] == pid {
			players = append(players, m[1])
		}
	}
	paused := map[string]float64{}
	for _, m := range rePlayerEvent.FindAllStringSubmatch(parts[2], -1) {
		at, okAt := boxClock(m[1])
		if !okAt || !slices.Contains(players, m[2]) {
			continue
		}
		if m[3] == "paused" {
			paused[m[2]] = at
			continue
		}
		if p, was := paused[m[2]]; was && at-p < adBlip {
			l.blips = append(l.blips, l.up-(now-p))
		}
		delete(paused, m[2])
	}
	return l, true
}

// adsSince is how long the ads took between two moments (ms), and whether one
// plays at the second.
func adsSince(blips []float64, from, to float64) (total float64, inAd bool) {
	var b []float64
	for _, t := range blips {
		if t > from+adSettle && t <= to {
			b = append(b, t)
		}
	}
	for i := 0; i < len(b); i++ {
		if i+1 == len(b) {
			if to-b[i] <= adBreakMax {
				return total + to - b[i], true
			}
			break
		}
		if gap := b[i+1] - b[i]; gap <= adBreakMax {
			if gap >= adBreakMin {
				total += gap
			}
			i++
		}
	}
	return total, false
}

// takeOutAds puts the place back where the title is, with its ads taken out.
func (r *reader) takeOutAds(o *model.Observation, l adLook, s *posSample) {
	if o.ContentID == 0 && numbered[o.App.ID] && l.app == o.App.ID && l.title == o.Hint.Title {
		o.ContentID = l.item // MiSalaTV's app on the box did not send it before beta 10
	}
	if s == nil || o.State != model.StatePlaying || !splicedApps[o.App.ID] {
		r.adsWait = 0
		return
	}
	// the state looked at is still the one playing: its clock gives the
	// place published now, or Android holds that at the title's length. So a
	// look stands while ADB does not answer.
	raw, clock := s.base+max(0, s.at-s.updated)*s.speed, l.base+max(0, s.at-l.updated)*l.speed
	same := l.app == o.App.ID && l.title == o.Hint.Title &&
		(math.Abs(raw-clock) < clockSlack || (s.length > 0 && raw >= s.length && clock >= raw))
	if !same {
		// just started, and ADB has yet to look: the place may be ads past
		// the real one, so it does not count
		if r.adsWait == 0 {
			r.adsWait = s.at
		}
		o.PositionUnsure = o.PositionUnsure || s.at-r.adsWait < adFirstLook
		return
	}
	from, base := l.updated, l.base
	if c := r.clocks[l.app]; c != nil && c.since > from {
		from, base = c.since, 0 // gone on to by itself, on the old state (reanchor)
	}
	ads, inAd := adsSince(l.blips, from, s.at)
	o.Ad = inAd
	place := base + max(0, s.at-from-ads)*l.speed
	if s.length > 0 && place > s.length+clockSlack {
		return // that state was of the title before
	}
	d := time.Duration(place) * time.Millisecond
	o.Position, o.HeldAt = &d, nil
}

// readAds looks at a spliced app over ADB, with no MiSalaTV app on the box.
func (r *reader) readAds(c shell, snap Snapshot) adLook {
	app := splicedApp(snap)
	if app == "" {
		r.ads = adLook{}
	} else if now := time.Now(); r.ads.app != app || now.Sub(r.adsAt) >= adLookGap {
		if out, err := c.Shell(adLookCmd, 20*time.Second); err == nil {
			r.ads, _ = parseAdLook(out, app)
			r.adsAt = now
		}
	}
	return r.ads
}
