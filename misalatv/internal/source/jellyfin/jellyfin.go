// Package jellyfin is the source for a Jellyfin server (and Emby, which
// Jellyfin was forked from and still speaks the same way): what it streams
// now, to any of its apps (TV, phone, browser), read from its sessions
// list every few seconds. Jellyfin knows exactly what plays (its TMDB,
// IMDb and TVDB ids), so nothing is guessed.
package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// App is what Jellyfin's sessions are recorded as; EmbyApp, Emby's.
var (
	App     = model.App{ID: "jellyfin", Name: "Jellyfin"}
	EmbyApp = model.App{ID: "emby", Name: "Emby"}
)

const (
	every    = 5 * time.Second
	ticksSec = 10_000_000 // Jellyfin counts time in 100 ns ticks
)

// Source polls one Jellyfin server.
type Source struct {
	URL      string // http://127.0.0.1:8096
	Key      string // its sign-in (Quick Connect) or an API key
	User     string // only this user's playback; "" = anyone's
	Emby     bool   // an Emby server: its own headers, sessions recorded as Emby
	DeviceID int64
	Log      *slog.Logger
	HTTP     *http.Client
	// Seen hears what each item Jellyfin plays is, exactly, by its id (the
	// session's MediaID): the server identifies the session with it.
	Seen func(mediaID string, id model.Identity)

	mu     sync.Mutex
	series map[string]ids // a show's ids, by Jellyfin's id
}

func (s *Source) Kind() string {
	if s.Emby {
		return "emby"
	}
	return "jellyfin"
}

func (s *Source) app() model.App {
	if s.Emby {
		return EmbyApp
	}
	return App
}

// setAuth names this MiSalaTV, with its sign-in: Jellyfin reads
// Authorization, Emby its own X-Emby-* headers.
func setAuth(h http.Header, token string, emby bool) {
	if emby {
		h.Set("X-Emby-Authorization", authHeader(""))
		if token != "" {
			h.Set("X-Emby-Token", token)
		}
		return
	}
	h.Set("Authorization", authHeader(token))
}

type ids struct {
	TMDB, TVDB int
	IMDb       string
}

type item struct {
	ID                string            `json:"Id"`
	Name              string            `json:"Name"`
	Type              string            `json:"Type"` // Movie, Episode, Audio, TvChannel…
	SeriesName        string            `json:"SeriesName"`
	SeriesID          string            `json:"SeriesId"`
	ParentIndexNumber int               `json:"ParentIndexNumber"` // season
	IndexNumber       int               `json:"IndexNumber"`       // episode
	ProductionYear    int               `json:"ProductionYear"`
	RunTimeTicks      int64             `json:"RunTimeTicks"`
	ProviderIDs       map[string]string `json:"ProviderIds"`
	MediaStreams      []stream          `json:"MediaStreams"`
}

type stream struct {
	Type           string `json:"Type"` // Video, Audio, Subtitle
	Codec          string `json:"Codec"`
	Width          int    `json:"Width"`
	Height         int    `json:"Height"`
	VideoRangeType string `json:"VideoRangeType"` // SDR, HDR10, DOVI, HLG…
	Channels       int    `json:"Channels"`
	BitRate        int    `json:"BitRate"`
	IsDefault      bool   `json:"IsDefault"`
	Profile        string `json:"Profile"`
}

type session struct {
	UserID     string `json:"UserId"`
	UserName   string `json:"UserName"`
	DeviceName string `json:"DeviceName"`
	Client     string `json:"Client"`
	Now        *item  `json:"NowPlayingItem"`
	PlayState  struct {
		PositionTicks int64 `json:"PositionTicks"`
		IsPaused      bool  `json:"IsPaused"`
	} `json:"PlayState"`
}

func (s *Source) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// ErrUnauthorized means the API key is wrong or was deleted.
var ErrUnauthorized = errors.New("jellyfin: the API key was refused: make a new one in Jellyfin's Dashboard → API Keys")

func (s *Source) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.URL, "/")+path, nil)
	if err != nil {
		return err
	}
	setAuth(req.Header, s.Key, s.Emby)
	req.Header.Set("Accept", "application/json")
	res, err := s.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return ErrUnauthorized
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("jellyfin: %s answered %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Check says whether the server answers with this key, and its name.
func (s *Source) Check(ctx context.Context) (string, error) {
	var info struct {
		ServerName string `json:"ServerName"`
	}
	if err := s.get(ctx, "/System/Info", &info); err != nil {
		return "", err
	}
	return info.ServerName, nil
}

// Users lists the server's users, by id, for picking whose playback counts.
func (s *Source) Users(ctx context.Context) (map[string]string, error) {
	var us []struct {
		ID   string `json:"Id"`
		Name string `json:"Name"`
	}
	if err := s.get(ctx, "/Users", &us); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, u := range us {
		out[u.ID] = u.Name
	}
	return out, nil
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
				s.Log.Info("Jellyfin is not answering", "err", err)
			}
			if fails == 3 { // a minute without it: nothing plays as far as we know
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

// Poll reads what plays now: the first film or episode streaming (to this
// user, when one is set), playing before paused.
func (s *Source) Poll(ctx context.Context) (model.Observation, error) {
	o := model.Observation{DeviceID: s.DeviceID, At: time.Now(), State: model.StateIdle, App: s.app()}
	var ss []session
	path := "/Sessions?ActiveWithinSeconds=120"
	if s.User != "" {
		path += "&ControllableByUserId=" + url.QueryEscape(s.User)
	}
	if err := s.get(ctx, path, &ss); err != nil {
		return o, err
	}
	var pick *session
	for i := range ss {
		x := &ss[i]
		if x.Now == nil || (x.Now.Type != "Movie" && x.Now.Type != "Episode") || (s.User != "" && x.UserID != s.User) {
			continue
		}
		if pick == nil || (pick.PlayState.IsPaused && !x.PlayState.IsPaused) {
			pick = x
		}
	}
	if pick == nil {
		return o, nil
	}
	it := pick.Now
	o.State = model.StatePlaying
	if pick.PlayState.IsPaused {
		o.State = model.StatePaused
	}
	o.MediaID = it.ID
	pos := time.Duration(pick.PlayState.PositionTicks / ticksSec * int64(time.Second))
	o.Position = &pos
	if it.RunTimeTicks > 0 {
		d := time.Duration(it.RunTimeTicks / ticksSec * int64(time.Second))
		o.Duration = &d
	}
	o.Video = videoOf(it.MediaStreams)
	id := model.Identity{Kind: model.KindMovie, Title: it.Name, Year: it.ProductionYear}
	own := idsOf(it.ProviderIDs)
	if it.Type == "Episode" {
		show := s.showIDs(ctx, it.SeriesID)
		id = model.Identity{Kind: model.KindEpisode, Title: it.SeriesName, Season: it.ParentIndexNumber, Episode: it.IndexNumber,
			EpisodeTitle: it.Name, TMDB: show.TMDB, TVDB: show.TVDB, IMDb: show.IMDb}
		o.Hint = model.Hint{Title: it.Name, Subtitle: it.SeriesName, Season: it.ParentIndexNumber, Episode: it.IndexNumber}
	} else {
		id.TMDB, id.TVDB, id.IMDb = own.TMDB, own.TVDB, own.IMDb
		o.Hint = model.Hint{Title: it.Name}
		if it.ProductionYear > 0 {
			o.Hint.Title = fmt.Sprintf("%s (%d)", it.Name, it.ProductionYear)
		}
	}
	// only what Jellyfin knows by an id is exact; the rest is identified
	// by its name like any app's
	if id.TMDB != 0 || id.IMDb != "" || id.TVDB != 0 {
		if id.Kind == model.KindMovie || (id.Season > 0 && id.Episode > 0) {
			o.Identity = &id
			if s.Seen != nil {
				s.Seen(it.ID, id)
			}
		}
	}
	return o, nil
}

// showIDs are a show's ids (an episode's own are the episode's): asked
// once per show.
func (s *Source) showIDs(ctx context.Context, seriesID string) ids {
	if seriesID == "" {
		return ids{}
	}
	s.mu.Lock()
	v, ok := s.series[seriesID]
	s.mu.Unlock()
	if ok {
		return v
	}
	var res struct {
		Items []item `json:"Items"`
	}
	q := "/Items?Ids=" + url.QueryEscape(seriesID) + "&Fields=ProviderIds"
	if s.Emby && s.User != "" { // Emby lists items as a user
		q = "/Users/" + url.PathEscape(s.User) + q
	}
	if err := s.get(ctx, q, &res); err != nil || len(res.Items) == 0 {
		return ids{}
	}
	v = idsOf(res.Items[0].ProviderIDs)
	s.mu.Lock()
	if s.series == nil {
		s.series = map[string]ids{}
	}
	s.series[seriesID] = v
	s.mu.Unlock()
	return v
}

func idsOf(p map[string]string) ids {
	var out ids
	for k, v := range p {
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
	return out
}

func videoOf(ss []stream) *model.Video {
	var v *model.Video
	for _, x := range ss {
		switch {
		case x.Type == "Video" && v == nil:
			v = &model.Video{Codec: codecName(x.Codec), Width: x.Width, Height: x.Height, HDR: hdrName(x.VideoRangeType)}
		case x.Type == "Audio" && v != nil && (v.Audio == "" || x.IsDefault):
			v.Audio, v.AudioChannels, v.AudioKbps = audioName(x.Codec, x.Profile), x.Channels, x.BitRate/1000
		}
	}
	return v
}

func codecName(c string) string {
	switch strings.ToLower(c) {
	case "hevc", "h265":
		return "HEVC"
	case "h264", "avc":
		return "H.264"
	case "av1":
		return "AV1"
	case "vp9":
		return "VP9"
	case "mpeg2video":
		return "MPEG-2"
	}
	return strings.ToUpper(c)
}

func hdrName(r string) string {
	switch {
	case r == "", r == "SDR":
		return "SDR"
	case strings.HasPrefix(r, "DOVI"):
		return "DV"
	case r == "HDR10Plus":
		return "HDR10+"
	}
	return r
}

func audioName(c, profile string) string {
	switch strings.ToLower(c) {
	case "eac3":
		if strings.Contains(profile, "Atmos") {
			return "Dolby Atmos"
		}
		return "Dolby Digital+"
	case "ac3":
		return "Dolby Digital"
	case "truehd":
		if strings.Contains(profile, "Atmos") {
			return "Dolby Atmos"
		}
		return "Dolby TrueHD"
	case "dts":
		return "DTS"
	case "aac":
		return "AAC"
	case "flac":
		return "FLAC"
	case "opus":
		return "Opus"
	}
	return strings.ToUpper(c)
}

// Quick is a Quick Connect request: Jellyfin shows nothing, you type Code
// in Jellyfin (your profile → Quick Connect) and this MiSalaTV gets its own
// sign-in, with no password or key copied anywhere.
type Quick struct {
	URL    string
	Code   string
	secret string
}

// deviceID names this MiSalaTV to Jellyfin (its list of devices).
const deviceID = "misalatv"

func authHeader(token string) string {
	h := `MediaBrowser Client="MiSalaTV", Device="MiSalaTV", DeviceId="` + deviceID + `", Version="1"`
	if token != "" {
		h += `, Token="` + token + `"`
	}
	return h
}

func call(ctx context.Context, hc *http.Client, method, base, path, body string, out any) error {
	return callAs(ctx, hc, false, method, base, path, body, out)
}

func callAs(ctx context.Context, hc *http.Client, emby bool, method, base, path, body string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	setAuth(req.Header, "", emby)
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return ErrQuickConnectOff
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("jellyfin: %s answered %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// ErrQuickConnectOff: the server turned Quick Connect off.
var ErrQuickConnectOff = errors.New("jellyfin: Quick Connect is off on that server: turn it on in its Dashboard → General")

// StartQuick asks the server for a Quick Connect code.
func StartQuick(ctx context.Context, hc *http.Client, base string) (*Quick, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	var r struct {
		Secret string `json:"Secret"`
		Code   string `json:"Code"`
	}
	if err := call(ctx, hc, http.MethodPost, base, "/QuickConnect/Initiate", "", &r); err != nil {
		return nil, err
	}
	if r.Secret == "" || r.Code == "" {
		return nil, errors.New("jellyfin: no Quick Connect code came back")
	}
	return &Quick{URL: base, Code: r.Code, secret: r.Secret}, nil
}

// Signed is this MiSalaTV's sign-in to a Jellyfin server, as one user.
type Signed struct {
	Token  string `json:"token"`
	UserID string `json:"user_id"`
	User   string `json:"user"`
}

// Wait polls until the code is allowed (then signs in) or ctx ends.
func (q *Quick) Wait(ctx context.Context, hc *http.Client) (Signed, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	for {
		var st struct {
			Authenticated bool `json:"Authenticated"`
		}
		if err := call(ctx, hc, http.MethodGet, q.URL, "/QuickConnect/Connect?Secret="+url.QueryEscape(q.secret), "", &st); err != nil {
			return Signed{}, err
		}
		if st.Authenticated {
			var a struct {
				AccessToken string `json:"AccessToken"`
				User        struct {
					ID   string `json:"Id"`
					Name string `json:"Name"`
				} `json:"User"`
			}
			b, _ := json.Marshal(map[string]string{"Secret": q.secret})
			if err := call(ctx, hc, http.MethodPost, q.URL, "/Users/AuthenticateWithQuickConnect", string(b), &a); err != nil {
				return Signed{}, err
			}
			return Signed{Token: a.AccessToken, UserID: a.User.ID, User: a.User.Name}, nil
		}
		select {
		case <-ctx.Done():
			return Signed{}, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// ErrBadSignIn: the user name or password was refused.
var ErrBadSignIn = errors.New("that user name or password was refused")

// SignIn signs this MiSalaTV in with a user name and password (Emby has no
// Quick Connect); only the sign-in it gets back is kept.
func SignIn(ctx context.Context, hc *http.Client, base, user, password string, emby bool) (Signed, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	var a struct {
		AccessToken string `json:"AccessToken"`
		User        struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"User"`
	}
	b, _ := json.Marshal(map[string]string{"Username": user, "Pw": password})
	err := callAs(ctx, hc, emby, http.MethodPost, base, "/Users/AuthenticateByName", string(b), &a)
	if errors.Is(err, ErrQuickConnectOff) { // 401: the generic refusal
		return Signed{}, ErrBadSignIn
	}
	if err != nil {
		return Signed{}, err
	}
	if a.AccessToken == "" {
		return Signed{}, ErrBadSignIn
	}
	return Signed{Token: a.AccessToken, UserID: a.User.ID, User: a.User.Name}, nil
}
