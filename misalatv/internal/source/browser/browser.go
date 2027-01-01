// Package browser is the source for MiSalaTV's browser extension: Chrome,
// Edge, Brave or Firefox on a computer report what a streaming site plays
// (from the page's media session and its video), and MiSalaTV treats that
// browser as one more device.
//
// The extension pushes; the server hands each report to the device's
// Source through a Hub.
package browser

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Event is what the extension reports about the tab that plays.
type Event struct {
	State    string  `json:"state"`    // playing, paused or idle
	Site     string  `json:"site"`     // one of Sites' keys
	MediaID  string  `json:"media_id"` // the site's id of what plays (Netflix /watch/<id>, YouTube ?v=)
	Title    string  `json:"title"`    // the media session's title
	Artist   string  `json:"artist"`   // its artist: the show, or the channel on YouTube
	Album    string  `json:"album"`
	Season   int     `json:"season"`   // when the page says it (Netflix "S2:E3", schema.org)
	Episode  int     `json:"episode"`  // 0 when unknown
	Position float64 `json:"position"` // seconds; negative when unknown
	Duration float64 `json:"duration"` // seconds; 0 when unknown (live)
	Ad       bool    `json:"ad"`
	Width    int     `json:"width"` // the video as it is decoded
	Height   int     `json:"height"`
	// the stream's types as the page declares them to the browser:
	// 'video/mp4; codecs="hvc1.2.4.L150"'
	VideoType string `json:"video_type"`
	// People: the film's director, then its lead actors, when the page
	// names them (schema.org)
	People    []string `json:"people"`
	AudioType string   `json:"audio_type"`
	// Browser is the browser and its version, as the extension says it
	// ("Google Chrome 143", "Zen 1.25.1b"): shown under the device's name
	Browser string `json:"browser"`
	// Version is the extension's own ("0.1.19"), shown in About
	Version string `json:"version"`
}

// Sites are the streaming sites the extension reads, by the key it sends,
// with their name. The app id MiSalaTV records is "web." + key, so the
// rules for each service (where it streams, Netflix and Prime from your
// account) apply as on a TV.
var Sites = map[string]string{
	"netflix":     "Netflix",
	"primevideo":  "Prime Video",
	"youtube":     "YouTube",
	"hbomax":      "HBO Max",
	"disneyplus":  "Disney+",
	"tubi":        "Tubi",
	"crunchyroll": "Crunchyroll",
	"appletv":     "Apple TV",
	"paramount":   "Paramount+",
	"peacock":     "Peacock",
	"hulu":        "Hulu",
	"mubi":        "MUBI",
	"vix":         "ViX",
	"pluto":       "Pluto TV",
	"usanetwork":  "USA Network",
	"nrk":         "NRK TV",
}

// AppID is the app id a site's sessions are recorded with.
func AppID(site string) string { return "web." + site }

// Observation turns a report into what the engine reads. ok is false for
// a site MiSalaTV does not know.
func (e Event) Observation(deviceID int64, at time.Time) (model.Observation, bool) {
	o := model.Observation{DeviceID: deviceID, At: at, State: model.StateIdle}
	if e.State != "playing" && e.State != "paused" {
		return o, true
	}
	name, ok := Sites[e.Site]
	if !ok {
		return o, false
	}
	o.State = model.StatePlaying
	if e.State == "paused" {
		o.State = model.StatePaused
	}
	o.App = model.App{ID: AppID(e.Site), Name: name}
	o.Hint = model.Hint{Title: clean(e.Title), Subtitle: clean(e.Artist)}
	if m := reViXEpisode.FindStringSubmatch(o.Hint.Title); m != nil && e.Episode == 0 {
		// "La Familia P. Luche, capítulo 1 temporada 1" (ViX's page title)
		o.Hint.Title = strings.TrimSpace(m[1])
		e.Episode, _ = strconv.Atoi(m[2])
		e.Season, _ = strconv.Atoi(m[3])
	}
	if e.Episode > 0 && e.Episode < 10000 && e.Season >= 0 && e.Season < 1000 {
		o.Hint.Season, o.Hint.Episode = e.Season, e.Episode
	}
	if o.Hint.Subtitle == "" {
		o.Hint.Subtitle = clean(e.Album)
	}
	if o.Hint.Title == name || reTagline.MatchString(o.Hint.Title) {
		o.Hint.Title = "" // a site that names only itself, or says its tagline
	}
	for _, p := range e.People {
		if p = clean(p); p != "" && len(o.Hint.People) < 6 && !strings.Contains(p, "\n") {
			o.Hint.People = append(o.Hint.People, p)
		}
	}
	o.MediaID = clean(e.MediaID)
	if o.MediaID == "" {
		o.MediaID = o.Hint.Title
	}
	if e.Duration > 0 && !math.IsInf(e.Duration, 0) && e.Duration < 24*3600 {
		d := time.Duration(e.Duration * float64(time.Second))
		o.Duration = &d
	}
	if e.Position >= 0 && !math.IsNaN(e.Position) && o.Duration != nil {
		p := time.Duration(e.Position * float64(time.Second))
		o.Position = &p
	}
	o.Ad = e.Ad
	v := model.Video{Audio: audioCodec(e.AudioType)}
	v.Codec, v.HDR = videoCodec(e.VideoType)
	if e.Width > 0 && e.Height > 0 {
		v.Width, v.Height = e.Width, e.Height
	}
	if v != (model.Video{}) {
		o.Video = &v
	}
	return o, true
}

// reTagline is a site's tagline taken for a title (Prime's home page:
// "Watch movies, TV shows, sports, and live TV").
// The same in the languages Prime and other sites speak.
var reTagline = regexp.MustCompile(`(?i)movies, tv shows|movies and tv|películas y series|series y películas|` +
	`filmes e séries|séries e filmes|films et séries|séries et films|filme und serien|serien und filme|` +
	`film e serie|serie tv e film|films en series|filmer och serier|film og serier|film og tv-serier|elokuvia ja sarjoja|` +
	`filmy i seriale|filmek és sorozatok|filmler ve diziler|фильмы и сериалы|映画やドラマ|映画、ドラマ|电影和电视剧|電影和電視劇|영화와 tv|` +
	`الأفلام والمسلسلات`)

var reViXEpisode = regexp.MustCompile(`(?i)^(.+?),\s*(?:capítulo|capitulo|episodio)\s+(\d{1,4})\s+temporada\s+(\d{1,3})$`)

func clean(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = strings.ToValidUTF8(s[:300], "") // not half a letter
	}
	return s
}

// Hub passes the extension's reports to each browser's Source.
type Hub struct {
	mu   sync.Mutex
	subs map[int64]chan model.Observation
}

// Send hands an observation to the browser's source; false if it is not
// running (the device was just removed) or is behind.
func (h *Hub) Send(o model.Observation) bool {
	h.mu.Lock()
	ch := h.subs[o.DeviceID]
	h.mu.Unlock()
	if ch == nil {
		return false
	}
	select {
	case ch <- o:
		return true
	default:
		return false
	}
}

func (h *Hub) join(id int64) chan model.Observation {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[int64]chan model.Observation{}
	}
	ch := make(chan model.Observation, 64)
	h.subs[id] = ch
	return ch
}

func (h *Hub) leave(id int64, ch chan model.Observation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[id] == ch {
		delete(h.subs, id)
	}
}

// Silence is how long a browser may go without reporting before it counts
// as closed: the extension reports every few seconds while a tab plays.
const Silence = 45 * time.Second

// Source is one browser with the extension.
type Source struct {
	Hub      *Hub
	DeviceID int64
	Silence  time.Duration // 0 = Silence
}

func (s *Source) Kind() string { return "browser" }

// Run passes on the browser's reports, and says it is off when they stop
// (the browser closed, the computer went to sleep). It keeps saying so, as
// a TV that is polled does: the engine closes a session only once "off"
// has lasted its grace period.
func (s *Source) Run(ctx context.Context, emit func(model.Observation)) error {
	quiet := s.Silence
	if quiet <= 0 {
		quiet = Silence
	}
	ch := s.Hub.join(s.DeviceID)
	defer s.Hub.leave(s.DeviceID, ch)
	tick := time.NewTicker(quiet / 3)
	defer tick.Stop()
	// a session left open (MiSalaTV restarted while a tab played) closes
	// too if the browser says nothing
	last := time.Now()
	var tabs twoTabs
	for {
		select {
		case <-ctx.Done():
			return nil
		case o := <-ch:
			last = time.Now()
			if tabs.keep(o) {
				emit(o)
			}
		case now := <-tick.C:
			if now.Sub(last) > quiet {
				emit(model.Observation{DeviceID: s.DeviceID, At: now, State: model.StateOff})
			}
		}
	}
}

// bothPlay is how recently two titles must have been reported playing to be
// two tabs at once: each tab reports every 5 s.
const bothPlay = 12 * time.Second

// twoTabs keeps to one of two tabs that play at the same time. The extension
// sends whichever reported last, so they took turns every few seconds and
// the session went from one to the other (2026-12-22).
type twoTabs struct {
	now, before string // the title followed, and the one before it
	nowAt       time.Time
	beforeAt    time.Time
	other       string // the tab left out while now plays
}

// keep says whether a report counts.
func (t *twoTabs) keep(o model.Observation) bool {
	if o.State != model.StatePlaying {
		*t = twoTabs{}
		return true
	}
	id := o.App.ID + " " + o.MediaID
	switch {
	case id == t.now:
	case id == t.other && o.At.Sub(t.nowAt) < bothPlay:
		return false
	case id == t.before && o.At.Sub(t.beforeAt) < bothPlay:
		// back so soon: it never stopped, so both play. The first one stays.
		t.now, t.other, t.before = id, t.now, ""
	default:
		t.before, t.beforeAt = t.now, t.nowAt
		t.now, t.other = id, ""
	}
	t.nowAt = o.At
	return true
}
