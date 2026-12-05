// Package roku listens to a Roku (stick, box or Roku TV) over its local
// control API (ECP, port 8060): the app in front, the player's state, its
// position and length, and the stream's format. Nothing to install and no
// pairing; the Roku only has to allow it: Settings → System → Advanced
// system settings → Control by mobile apps → Network access → Enabled
// (in "Limited" it says which app is open, but not what it plays).
package roku

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source"
)

// Port is ECP's.
const Port = "8060"

// channels gives the apps MiSalaTV already knows on other devices the same
// id, so they are the same service everywhere (Netflix is matched by your
// account's activity, Prime by its history, the rest by what streams
// where). Others are "roku.<name>".
var channels = map[string]string{
	"12":     "netflix",
	"13":     "amazon",
	"837":    "youtube.leanback.v4",
	"291097": "com.disney.disneyplus-prod",
	"61322":  "com.wbd.stream",
	"13535":  "plex",
	"41468":  "com.tubitv.ott.tubi",
	"2285":   "hulu",
	"551012": "com.apple.appletv",
}

// Source watches one Roku.
type Source struct {
	Host     string // IP or name; :8060 is added
	DeviceID int64
	Poll     time.Duration // 0 = 5 s
	Retry    time.Duration // while it does not answer; 0 = 30 s
	Log      *slog.Logger
	Client   *http.Client // nil = 4 s timeout

	// ID is the Roku's serial number, "" until learnt.
	ID string
	// Find lists the Rokus on the network now, to follow this one when the
	// router gives it another address. nil = never look.
	Find func(ctx context.Context) []source.Candidate
	// Moved is told the address and serial when either is new.
	Moved func(host, id string)

	limitedSaid bool
}

// Kind implements source.Source.
func (s *Source) Kind() string { return "roku" }

func (s *Source) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// Run implements source.Source.
func (s *Source) Run(ctx context.Context, emit func(model.Observation)) error {
	if s.Host == "" {
		return errors.New("roku: no host")
	}
	poll, retry := s.Poll, s.Retry
	if poll <= 0 {
		poll = 5 * time.Second
	}
	if retry <= 0 {
		retry = 30 * time.Second
	}
	fails, wasOff := 0, false
	for {
		o, err := s.observe(ctx)
		wait := poll
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			fails++
			if !wasOff {
				s.log().Info("roku not answering", "host", s.Host, "err", err)
				emit(model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateOff})
				wasOff = true
			}
			if fails >= 2 && s.Find != nil {
				s.follow(ctx)
			}
			wait = retry
		} else {
			fails, wasOff = 0, o.State == model.StateOff
			emit(o)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// follow looks for this Roku at another address, by its serial.
func (s *Source) follow(ctx context.Context) {
	if s.ID == "" {
		return
	}
	for _, c := range s.Find(ctx) {
		if c.ID == s.ID && c.Host != s.Host {
			s.log().Info("roku moved", "from", s.Host, "to", c.Host)
			s.Host = c.Host
			if s.Moved != nil {
				s.Moved(c.Host, s.ID)
			}
			return
		}
	}
}

func (s *Source) get(ctx context.Context, path string) ([]byte, int, error) {
	c := s.Client
	if c == nil {
		c = &http.Client{Timeout: 4 * time.Second}
	}
	host := s.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(host, Port)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+host+path, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return b, resp.StatusCode, err
}

type deviceInfo struct {
	Serial    string `xml:"serial-number"`
	PowerMode string `xml:"power-mode"`
}

type activeApp struct {
	App struct {
		ID   string `xml:"id,attr"`
		Type string `xml:"type,attr"` // appl, home (the home screen), screensaver
		Name string `xml:",chardata"`
	} `xml:"app"`
	Screensaver *struct{} `xml:"screensaver"`
}

type player struct {
	State  string `xml:"state,attr"`
	Plugin struct {
		ID   string `xml:"id,attr"`
		Name string `xml:"name,attr"`
	} `xml:"plugin"`
	Format struct {
		Audio    string `xml:"audio,attr"`
		Video    string `xml:"video,attr"`
		VideoRes string `xml:"video_res,attr"`
	} `xml:"format"`
	Position string `xml:"position"`
	Duration string `xml:"duration"`
	IsLive   bool   `xml:"is_live"`
}

func (s *Source) observe(ctx context.Context) (model.Observation, error) {
	o := model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateIdle}
	b, code, err := s.get(ctx, "/query/device-info")
	if err != nil {
		return o, err
	}
	if code != http.StatusOK {
		return o, fmt.Errorf("device-info: %d", code)
	}
	var di deviceInfo
	if err := xml.Unmarshal(b, &di); err != nil {
		return o, fmt.Errorf("device-info: %w", err)
	}
	if di.Serial != "" && di.Serial != s.ID {
		first := s.ID == ""
		s.ID = di.Serial
		if s.Moved != nil && first {
			s.Moved(s.Host, s.ID)
		}
	}
	// a Roku TV in standby, or a stick whose TV is off ("DisplayOff")
	if pm := di.PowerMode; pm != "" && pm != "PowerOn" {
		o.State = model.StateOff
		return o, nil
	}
	b, code, err = s.get(ctx, "/query/active-app")
	if err != nil || code != http.StatusOK {
		return o, fmt.Errorf("active-app: %d %v", code, err)
	}
	var aa activeApp
	if err := xml.Unmarshal(b, &aa); err != nil {
		return o, fmt.Errorf("active-app: %w", err)
	}
	if aa.App.ID == "" || aa.Screensaver != nil || aa.App.Type == "home" || aa.App.Type == "screensaver" {
		return o, nil // the home screen (its previews play video) or the screensaver
	}
	o.App = appOf(aa.App.ID, strings.TrimSpace(aa.App.Name))
	b, code, err = s.get(ctx, "/query/media-player")
	if err != nil {
		return o, err
	}
	if code == http.StatusForbidden {
		// "Limited" network access: the app is known, not what it does. An
		// open video app is taken as playing, so the time still counts.
		if !s.limitedSaid {
			s.log().Warn("roku in Limited mode: turn on Settings → System → Advanced system settings → Control by mobile apps → Network access → Enabled", "host", s.Host)
			s.limitedSaid = true
		}
		o.State = model.StatePlaying
		return o, nil
	}
	if code != http.StatusOK {
		return o, fmt.Errorf("media-player: %d", code)
	}
	var p player
	if err := xml.Unmarshal(b, &p); err != nil {
		return o, fmt.Errorf("media-player: %w", err)
	}
	return withPlayer(o, p), nil
}

// appOf names a channel the way the rest of MiSalaTV knows it.
func appOf(id, name string) model.App {
	if known, ok := channels[id]; ok {
		return model.App{ID: known, Name: name}
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	slug := b.String()
	if slug == "" {
		slug = id
	}
	return model.App{ID: "roku." + slug, Name: name}
}

func withPlayer(o model.Observation, p player) model.Observation {
	if p.Plugin.ID == "native-ui" {
		return o // the Roku's own screens playing a preview, not the app
	}
	switch p.State {
	case "play", "buffer", "startup", "open":
		o.State = model.StatePlaying
	case "pause":
		o.State = model.StatePaused
	default: // none, stop, close: the app is open, nothing plays
		return o
	}
	if pos, ok := ms(p.Position); ok {
		o.Position = &pos
	}
	if d, ok := ms(p.Duration); ok && d > 0 && !p.IsLive {
		o.Duration = &d
	}
	o.Video = video(p.Format.Video, p.Format.VideoRes, p.Format.Audio)
	return o
}

// ms reads "123456 ms".
func ms(s string) (time.Duration, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "ms"))
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return time.Duration(n) * time.Millisecond, true
}

func video(codec, res, audio string) *model.Video {
	v := &model.Video{}
	c := strings.ToLower(codec)
	switch {
	case strings.HasPrefix(c, "dvh"):
		v.Codec, v.HDR = "Dolby Vision", "DV"
	case strings.HasPrefix(c, "hevc"), strings.HasPrefix(c, "h265"):
		v.Codec = "HEVC"
	case strings.HasPrefix(c, "avc"), strings.HasPrefix(c, "h264"), strings.HasPrefix(c, "mpeg4"):
		v.Codec = "H.264"
	case strings.HasPrefix(c, "vp9"):
		v.Codec = "VP9"
	case strings.HasPrefix(c, "av1"):
		v.Codec = "AV1"
	}
	if w, h, ok := strings.Cut(res, "x"); ok {
		v.Width, _ = strconv.Atoi(strings.TrimSpace(w))
		v.Height, _ = strconv.Atoi(strings.TrimSpace(h))
	}
	switch a := strings.ToLower(audio); {
	case strings.Contains(a, "eac3"), strings.Contains(a, "ec3"):
		v.Audio = "Dolby Digital+"
	case strings.Contains(a, "ac3"):
		v.Audio = "Dolby Digital"
	case strings.Contains(a, "aac"):
		v.Audio = "AAC"
	case strings.Contains(a, "dts"):
		v.Audio = "DTS"
	}
	if v.Codec == "" && v.Width == 0 && v.Audio == "" {
		return nil
	}
	return v
}
