// Package kodi is the source for Kodi (on a TV box, a PC, a Raspberry Pi):
// what its video player plays, read every few seconds through Kodi's
// JSON-RPC web interface (Settings → Services → Control → "Allow remote
// control via HTTP"). A film or episode from Kodi's library comes with its
// TMDB, IMDb or TVDB id; a loose file only with its name.
package kodi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// App is what Kodi's sessions are recorded as.
var App = model.App{ID: "kodi", Name: "Kodi"}

const every = 5 * time.Second

// Source polls one Kodi.
type Source struct {
	Host     string // 192.168.1.249:8080
	User     string // the web interface's user ("kodi")
	Password string
	DeviceID int64
	Log      *slog.Logger
	HTTP     *http.Client
	// Seen hears what each item Kodi plays is, exactly, when its library
	// says (by the session's MediaID).
	Seen func(mediaID string, id model.Identity)

	mu    sync.Mutex
	shows map[int]ids
}

func (s *Source) Kind() string { return "kodi" }

type ids struct {
	TMDB, TVDB int
	IMDb       string
}

// ErrUnauthorized: the user or password of Kodi's web interface is wrong.
var ErrUnauthorized = errors.New("kodi: wrong user or password (Settings → Services → Control)")

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Source) call(ctx context.Context, method string, params any, out any) error {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	host := s.Host
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(host, "/")+"/jsonrpc", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.User != "" || s.Password != "" {
		req.SetBasicAuth(s.User, s.Password)
	}
	hc := s.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("kodi: %s answered %s", method, res.Status)
	}
	var r struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcErr         `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&r); err != nil { // a reply is a few KB
		return err
	}
	if r.Error != nil {
		return fmt.Errorf("kodi: %s: %s", method, r.Error.Message)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}

// Check says whether Kodi answers with these credentials, and its name.
func (s *Source) Check(ctx context.Context) (string, error) {
	var r struct {
		Name    string `json:"name"`
		Version struct {
			Major int `json:"major"`
			Minor int `json:"minor"`
		} `json:"version"`
	}
	if err := s.call(ctx, "Application.GetProperties", map[string]any{"properties": []string{"name", "version"}}, &r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %d.%d", r.Name, r.Version.Major, r.Version.Minor), nil
}

// Run implements source.Source.
func (s *Source) Run(ctx context.Context, emit func(model.Observation)) error {
	t := time.NewTicker(every)
	defer t.Stop()
	fails := 0
	for {
		o, err := s.Poll(ctx)
		switch {
		case err == nil:
			fails = 0
			emit(o)
		case ctx.Err() != nil:
			return nil
		default:
			fails++
			if fails == 1 && s.Log != nil {
				s.Log.Info("Kodi is not answering", "err", err)
			}
			if fails == 3 { // closed, or the box is off
				emit(model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateOff})
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

type kodiTime struct {
	Hours, Minutes, Seconds, Milliseconds int
}

func (t kodiTime) dur() time.Duration {
	return time.Duration(t.Hours)*time.Hour + time.Duration(t.Minutes)*time.Minute + time.Duration(t.Seconds)*time.Second
}

type item struct {
	ID        int               `json:"id"`
	Type      string            `json:"type"` // movie, episode, unknown (a loose file), song…
	Label     string            `json:"label"`
	Title     string            `json:"title"`
	ShowTitle string            `json:"showtitle"`
	TVShowID  int               `json:"tvshowid"`
	Season    int               `json:"season"`
	Episode   int               `json:"episode"`
	Year      int               `json:"year"`
	File      string            `json:"file"`
	UniqueID  map[string]string `json:"uniqueid"`
	IMDb      string            `json:"imdbnumber"`
	Stream    struct {
		Video []struct {
			Codec    string `json:"codec"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			HDRType  string `json:"hdrtype"`
			Duration int    `json:"duration"`
		} `json:"video"`
		Audio []struct {
			Codec    string `json:"codec"`
			Channels int    `json:"channels"`
		} `json:"audio"`
	} `json:"streamdetails"`
}

// Poll reads what Kodi's video player plays now.
func (s *Source) Poll(ctx context.Context) (model.Observation, error) {
	o := model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateIdle, App: App}
	var players []struct {
		ID   int    `json:"playerid"`
		Type string `json:"type"`
	}
	if err := s.call(ctx, "Player.GetActivePlayers", map[string]any{}, &players); err != nil {
		return o, err
	}
	pid := -1
	for _, p := range players {
		if p.Type == "video" {
			pid = p.ID
		}
	}
	if pid < 0 {
		return o, nil
	}
	var props struct {
		Time      kodiTime `json:"time"`
		TotalTime kodiTime `json:"totaltime"`
		Speed     int      `json:"speed"`
	}
	if err := s.call(ctx, "Player.GetProperties", map[string]any{"playerid": pid, "properties": []string{"time", "totaltime", "speed"}}, &props); err != nil {
		return o, err
	}
	var got struct {
		Item item `json:"item"`
	}
	if err := s.call(ctx, "Player.GetItem", map[string]any{"playerid": pid,
		"properties": []string{"title", "showtitle", "tvshowid", "season", "episode", "year", "file", "uniqueid", "imdbnumber", "streamdetails"}}, &got); err != nil {
		return o, err
	}
	it := got.Item
	if it.Type != "movie" && it.Type != "episode" && it.Type != "unknown" {
		return o, nil // music videos, pictures
	}
	o.State = model.StatePlaying
	if props.Speed == 0 {
		o.State = model.StatePaused
	}
	pos, total := props.Time.dur(), props.TotalTime.dur()
	o.Position = &pos
	if total > 0 {
		o.Duration = &total
	}
	o.MediaID = it.File
	if o.MediaID == "" {
		o.MediaID = it.Type + ":" + strconv.Itoa(it.ID)
	}
	if len(it.Stream.Video) > 0 {
		v := it.Stream.Video[0]
		o.Video = &model.Video{Codec: codecName(v.Codec), Width: v.Width, Height: v.Height, HDR: hdrName(v.HDRType)}
		if len(it.Stream.Audio) > 0 {
			o.Video.Audio, o.Video.AudioChannels = audioName(it.Stream.Audio[0].Codec), it.Stream.Audio[0].Channels
		}
	}
	title := it.Title
	if title == "" {
		title = it.Label
	}
	switch it.Type {
	case "episode":
		o.Hint = model.Hint{Title: title, Subtitle: it.ShowTitle, Season: it.Season, Episode: it.Episode}
		show := s.showIDs(ctx, it.TVShowID)
		if (show.TMDB != 0 || show.TVDB != 0 || show.IMDb != "") && it.Season > 0 && it.Episode > 0 {
			s.seen(o.MediaID, model.Identity{Kind: model.KindEpisode, Title: it.ShowTitle, Season: it.Season, Episode: it.Episode,
				EpisodeTitle: title, TMDB: show.TMDB, TVDB: show.TVDB, IMDb: show.IMDb})
		}
	case "movie":
		o.Hint = model.Hint{Title: title}
		if it.Year > 0 {
			o.Hint.Title = fmt.Sprintf("%s (%d)", title, it.Year)
		}
		own := idsOf(it.UniqueID, it.IMDb)
		if own.TMDB != 0 || own.IMDb != "" || own.TVDB != 0 {
			s.seen(o.MediaID, model.Identity{Kind: model.KindMovie, Title: title, Year: it.Year, TMDB: own.TMDB, TVDB: own.TVDB, IMDb: own.IMDb})
		}
	default: // a file outside the library: its name, cleaned
		o.Hint = model.Hint{Title: fileTitle(it.Label, it.File)}
	}
	return o, nil
}

func (s *Source) seen(mediaID string, id model.Identity) {
	if s.Seen != nil {
		s.Seen(mediaID, id)
	}
}

// showIDs are a library show's ids (an episode's own are the episode's).
func (s *Source) showIDs(ctx context.Context, show int) ids {
	if show <= 0 {
		return ids{}
	}
	s.mu.Lock()
	v, ok := s.shows[show]
	s.mu.Unlock()
	if ok {
		return v
	}
	var r struct {
		Details struct {
			UniqueID map[string]string `json:"uniqueid"`
			IMDb     string            `json:"imdbnumber"`
		} `json:"tvshowdetails"`
	}
	if err := s.call(ctx, "VideoLibrary.GetTVShowDetails", map[string]any{"tvshowid": show, "properties": []string{"uniqueid", "imdbnumber"}}, &r); err != nil {
		return ids{}
	}
	v = idsOf(r.Details.UniqueID, r.Details.IMDb)
	s.mu.Lock()
	if s.shows == nil {
		s.shows = map[int]ids{}
	}
	s.shows[show] = v
	s.mu.Unlock()
	return v
}

func idsOf(u map[string]string, imdbnumber string) ids {
	var out ids
	for k, v := range u {
		switch strings.ToLower(k) {
		case "tmdb":
			out.TMDB, _ = strconv.Atoi(v)
		case "tvdb":
			out.TVDB, _ = strconv.Atoi(v)
		case "imdb":
			if strings.HasPrefix(v, "tt") {
				out.IMDb = v
			}
		}
	}
	if out.IMDb == "" && strings.HasPrefix(imdbnumber, "tt") {
		out.IMDb = imdbnumber
	}
	return out
}

// fileTitle is a loose file's title from its name: its folder's first
// when that says the year (a release's folder is the tidiest name; the file
// inside often starts with the group), else the file's.
// "Heat.1995.1080p.BluRay.x264/heat-1080p.mkv" → "Heat (1995)".
func fileTitle(label, file string) string {
	file = strings.ReplaceAll(file, `\`, "/")
	if dir := path.Base(path.Dir(file)); file != "" && dir != "." && dir != "/" {
		if t, year := cleanName(dir, false); year {
			return t
		}
	}
	n := path.Base(file)
	if file == "" {
		n = label
	}
	t, _ := cleanName(n, true)
	return t
}

// cleanName drops a release name's dots, extension, tags and leading group
// ("blow-"); year says it found the year, kept as "Title (1995)".
func cleanName(n string, isFile bool) (string, bool) {
	if ext := path.Ext(n); isFile && len(ext) >= 3 && len(ext) <= 5 {
		n = strings.TrimSuffix(n, ext)
	}
	n = strings.NewReplacer(".", " ", "_", " ").Replace(n)
	words := strings.Fields(n)
	if len(words) > 1 {
		if g, rest, ok := strings.Cut(words[0], "-"); ok && g != "" && rest != "" && len(g) <= 8 && strings.ToLower(g) == g {
			words[0] = rest // "blow-bad" → "bad"
		}
	}
	for i, w := range words {
		w = strings.Trim(w, "()[]")
		if y, err := strconv.Atoi(w); err == nil && y >= 1900 && y <= 2100 && i > 0 {
			return strings.Join(words[:i], " ") + " (" + w + ")", true
		}
		switch strings.ToLower(w) {
		case "1080p", "2160p", "720p", "480p", "4k", "bluray", "webrip", "web-dl", "hdtv", "x264", "x265", "hevc", "remux":
			if i > 0 {
				return strings.Join(words[:i], " "), false
			}
		}
	}
	return strings.Join(words, " "), false
}

func codecName(c string) string {
	switch strings.ToLower(c) {
	case "hevc", "h265":
		return "HEVC"
	case "h264", "avc1":
		return "H.264"
	case "av1":
		return "AV1"
	case "vp9":
		return "VP9"
	}
	return strings.ToUpper(c)
}

func hdrName(h string) string {
	switch strings.ToLower(h) {
	case "", "sdr":
		return "SDR"
	case "dolbyvision":
		return "DV"
	case "hdr10":
		return "HDR10"
	case "hlg":
		return "HLG"
	}
	return h
}

func audioName(c string) string {
	switch strings.ToLower(c) {
	case "eac3":
		return "Dolby Digital+"
	case "ac3":
		return "Dolby Digital"
	case "truehd":
		return "Dolby TrueHD"
	case "dts", "dca":
		return "DTS"
	case "aac":
		return "AAC"
	case "flac":
		return "FLAC"
	}
	return strings.ToUpper(c)
}

// Addr is where this Kodi is.
func (s *Source) Addr() string { return s.Host }
