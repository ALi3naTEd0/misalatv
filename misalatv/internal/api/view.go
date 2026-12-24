package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink/simkl"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Session is one viewing as the dashboard shows it.
type Session struct {
	ID          int64      `json:"id"`
	Device      Device     `json:"device"`
	App         App        `json:"app"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	Open        bool       `json:"open"`
	Hidden      string     `json:"hidden,omitempty"`
	PlayedSecs  int        `json:"played_secs"`
	PositionSec *int       `json:"position_secs,omitempty"`      // furthest point reached
	LiveSec     *int       `json:"live_position_secs,omitempty"` // last sample
	Hint        *Hint      `json:"hint,omitempty"`               // what the device published
	Quality     *Quality   `json:"quality,omitempty"`
	Items       []Item     `json:"items"`
	// Progress is 0-1 of the current item's runtime, from the live position
	// while open, else the furthest one. Omitted without a runtime.
	Progress *float64 `json:"progress,omitempty"`
	// Estimated: the app does not say its place in the title; Progress goes
	// by where you left it and what has played since.
	Estimated bool `json:"progress_estimated,omitempty"`
	// DurationSecs is the length of what plays as the device says it, while
	// open (the browser's video): exacter than TMDB's runtime, and known for
	// titles TMDB has none for.
	DurationSecs *int `json:"duration_secs,omitempty"`
	// EndsAt is when what plays now will finish by the server's clock: now
	// plus what is left. Only for an open session with a known runtime.
	EndsAt       *time.Time `json:"ends_at,omitempty"`
	AutoNextFrom *int64     `json:"auto_next_from,omitempty"`
	// Live says the session is not recorded (ID 0) but read live from a
	// source: "plex". It cannot be identified or hidden; the source knows it.
	Live   string `json:"live,omitempty"`
	Paused bool   `json:"paused,omitempty"`
	Ad     bool   `json:"ad,omitempty"` // in an ad break right now
	// NotInProfile names the service whose profile history was read after
	// this session ended without it showing up: probably someone else
	// watched, on another profile.
	NotInProfile string `json:"not_in_profile,omitempty"`
}

// App is the app that played it.
type App struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Hint is what the device itself said was playing.
type Hint struct {
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Season   int    `json:"season,omitempty"`
	Episode  int    `json:"episode,omitempty"`
}

// Quality is what the device actually decoded, in the words a person uses.
type Quality struct {
	Resolution string `json:"resolution,omitempty"` // 4K, 1080p, 720p, 576p
	Grade      string `json:"grade,omitempty"`      // UHD (4K) or HD (1080p, 720p), shown after the resolution: "4K UHD", "1080p HD"
	UHD        bool   `json:"uhd,omitempty"`        // 4K, for apps from before Grade
	Codec      string `json:"codec,omitempty"`      // HEVC, AV1, H.264, VP9
	HDR        string `json:"hdr,omitempty"`        // HDR, HDR10+, HLG, Dolby Vision; "" for SDR (not shown)
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Label      string `json:"label"`           // "4K UHD · HEVC · Dolby Vision"
	Audio      string `json:"audio,omitempty"` // "Dolby Digital+ 5.1 · 640 kbps"
}

// Item is what the session was.
type Item struct {
	ID           int64  `json:"id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Year         int    `json:"year,omitempty"`
	Season       int    `json:"season,omitempty"`
	Episode      int    `json:"episode,omitempty"`
	EpisodeTitle string `json:"episode_title,omitempty"`
	Poster       string `json:"poster,omitempty"`
	RuntimeMin   int    `json:"runtime_min,omitempty"`
	RuntimeEst   bool   `json:"runtime_estimated,omitempty"`
	Guessed      bool   `json:"guessed,omitempty"` // a guess from your progress: confirm to send
	IDs          IDs    `json:"ids"`
	// Peek: it barely showed (an app went on to it by itself), so it is not
	// what you watched last. Only in lists.
	Peek       bool                `json:"peek,omitempty"`
	Links      []Link              `json:"links"`
	Deliveries map[string]Delivery `json:"deliveries"`
}

// IDs are the item's external IDs (of the show, for episodes).
type IDs struct {
	TMDB int    `json:"tmdb,omitempty"`
	TVDB int    `json:"tvdb,omitempty"`
	IMDb string `json:"imdb,omitempty"`
}

// Link is a small icon link to a site that knows the title. MiSalaTV is not
// a database; it points to the ones people use.
type Link struct {
	Site string `json:"site"` // imdb | tmdb | trakt | simkl
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Delivery is the item's status with one destination.
type Delivery struct {
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// deliveries are an item's to the services you have on: what is left of one
// you disconnected (still waiting, not listed there) is nobody's business now.
func (a *API) deliveries(ctx context.Context, itemID int64) ([]model.Delivery, error) {
	dels, err := a.Store.Deliveries(ctx, itemID)
	return slices.DeleteFunc(dels, func(d model.Delivery) bool { return !slices.Contains(a.Sinks, d.Sink) }), err
}

func (a *API) view(ctx context.Context, s *model.Session, devs map[int64]store.Device) (Session, error) {
	d := devs[s.DeviceID]
	v := Session{
		ID: s.ID, Device: Device{ID: d.ID, Kind: d.Kind, Name: d.Name}, App: App{ID: s.App.ID, Name: s.App.Name},
		StartedAt: s.StartedAt, EndedAt: s.EndedAt, LastSeenAt: s.LastSeenAt, Open: s.Open, Hidden: string(s.Hidden),
		PlayedSecs: int(s.Played.Seconds()), PositionSec: secs(s.Position), LiveSec: secs(s.LivePosition),
		Quality: QualityOf(s.Video), Items: []Item{}, AutoNextFrom: s.AutoNextFrom,
	}
	if h := s.Hint; h.Title != "" || h.Subtitle != "" || h.Season != 0 || h.Episode != 0 {
		v.Hint = &Hint{Title: h.Title, Subtitle: h.Subtitle, Season: h.Season, Episode: h.Episode}
	}
	items, err := a.Store.Items(ctx, s.ID)
	if err != nil {
		return v, err
	}
	for _, it := range items {
		dels, err := a.deliveries(ctx, it.ID)
		if err != nil {
			return v, err
		}
		matches, err := a.Store.Matches(ctx, it.Identity)
		if err != nil {
			return v, err
		}
		iv := Item{ID: it.ID, Kind: string(it.Kind), Title: it.Title, Year: it.Year, Season: it.Season,
			Episode: it.Episode, EpisodeTitle: model.EpisodeName(it.EpisodeTitle), Poster: it.Poster, RuntimeMin: it.RuntimeMinutes,
			RuntimeEst: it.RuntimeEstimated, Guessed: it.Guessed, IDs: IDs{TMDB: it.TMDB, TVDB: it.TVDB, IMDb: it.IMDb},
			Links: LinksOf(it.Identity, matches), Deliveries: map[string]Delivery{}}
		for _, dl := range dels {
			iv.Deliveries[dl.Sink] = Delivery{Status: string(dl.Status), Error: dl.Error, UpdatedAt: dl.UpdatedAt}
		}
		v.Items = append(v.Items, iv)
	}
	if len(items) == 0 && a.notInProfile(s) {
		v.NotInProfile, _ = a.ProfileRead(s.App.ID)
	}
	// Progress and the end time follow the last item: on autoplay splits and
	// multi-episode sessions, it is the one playing.
	var total time.Duration
	if n := len(v.Items); n > 0 && v.Items[n-1].RuntimeMin > 0 {
		total = time.Duration(v.Items[n-1].RuntimeMin) * time.Minute
	}
	if s.Open && a.LiveDuration != nil {
		if d := a.LiveDuration(s.ID); d != nil && *d >= time.Minute {
			total = *d
			v.DurationSecs = secs(d)
		}
	}
	if total > 0 {
		pos := s.Position
		if s.Open && s.LivePosition != nil {
			pos = s.LivePosition
		}
		if pos != nil {
			p := min(1, max(0, float64(*pos)/float64(total)))
			v.Progress = &p
			v.Estimated = s.Open && s.Position == nil
			if s.Open && *pos < total {
				end := a.now().Add(total - *pos).Truncate(time.Second)
				v.EndsAt = &end
			}
		}
	}
	return v, nil
}

// notInProfile: a closed, unidentified session of some length, from the last
// week, that a read of the profile's history well after it ended did not
// match. (Netflix and Prime list a title a few minutes in.)
func (a *API) notInProfile(s *model.Session) bool {
	if a.ProfileRead == nil || s.ID == 0 || s.Open || s.Hidden != model.Shown || s.EndedAt == nil ||
		(s.Hint.Title != "" && !strings.HasPrefix(s.App.ID, "web.")) || // the history did name it
		s.Played < 5*time.Minute || a.now().Sub(*s.EndedAt) > 7*24*time.Hour {
		return false
	}
	svc, at := a.ProfileRead(s.App.ID)
	last := s.LastPlayAt
	if last.IsZero() {
		last = *s.EndedAt
	}
	return svc != "" && last.Before(at.Add(-15*time.Minute))
}

func secs(d *time.Duration) *int {
	if d == nil {
		return nil
	}
	n := int(d.Seconds())
	return &n
}

// QualityOf turns a decoded format into plain words. Resolution goes by
// width or height: scope films are 3840×1606 (still 4K) or 1920×800 (still
// 1080p), and 4:3 masters 1440×1080 (still 1080p). SDR is the norm, so it is
// left out; plain HDR10 is just "HDR", the other formats are named.
func QualityOf(v *model.Video) *Quality {
	if v == nil || (v.Width == 0 && v.Codec == "" && v.HDR == "" && v.Audio == "") {
		return nil
	}
	q := &Quality{Codec: v.Codec, Width: v.Width, Height: v.Height}
	switch w, h := v.Width, v.Height; {
	case w == 0 && h == 0:
	case w >= 3000 || h >= 2000:
		q.Resolution, q.Grade, q.UHD = "4K", "UHD", true
	case w >= 1800 || h >= 1000:
		q.Resolution, q.Grade = "1080p", "HD"
	case w >= 1200 || h >= 700:
		q.Resolution, q.Grade = "720p", "HD"
	default:
		q.Resolution = fmt.Sprintf("%dp", h)
	}
	switch strings.ToUpper(v.HDR) {
	case "", "SDR":
	case "DV", "DOLBY VISION":
		q.HDR = "Dolby Vision"
	case "HDR10":
		q.HDR = "HDR"
	case "HDR10+", "HDR10PLUS":
		q.HDR = "HDR10+"
	default:
		q.HDR = strings.ToUpper(v.HDR)
	}
	if q.Codec == "Dolby Vision" { // the decoder's name for it; the range says it already
		q.Codec = ""
		if q.HDR == "" {
			q.HDR = "Dolby Vision"
		}
	}
	var parts []string
	if q.Resolution != "" {
		parts = append(parts, strings.TrimSpace(q.Resolution+" "+q.Grade))
	}
	for _, p := range []string{q.Codec, q.HDR} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	q.Label = strings.Join(parts, " · ")
	q.Audio = AudioLabel(v.Audio, v.AudioChannels, v.AudioKbps)
	return q
}

// AudioLabel names an audio format: "Dolby Digital+ 5.1 · 640 kbps".
func AudioLabel(codec string, channels, kbps int) string {
	if codec == "" {
		return ""
	}
	s := codec
	switch {
	case channels == 1:
		s += " mono"
	case channels == 2:
		s += " stereo"
	case channels > 2:
		s += fmt.Sprintf(" %d.1", channels-1)
	}
	if kbps > 0 {
		s += fmt.Sprintf(" · %d kbps", kbps)
	}
	return s
}

// LinksOf builds a title's links: IMDb and TMDB from its ids, Trakt and
// Simkl only when they have it (matches: the store's Matches), as a link to
// a site that does not know the title leads nowhere.
func LinksOf(id model.Identity, matches map[string]string) []Link {
	links := []Link{}
	ep := id.Kind == model.KindEpisode && id.Season > 0 && id.Episode > 0
	if id.IMDb != "" {
		// for episodes it is the show's IMDb id: the episode's own is not kept
		links = append(links, Link{Site: "imdb", Name: "IMDb", URL: "https://www.imdb.com/title/" + id.IMDb + "/"})
	}
	if id.TMDB != 0 {
		u := fmt.Sprintf("https://www.themoviedb.org/movie/%d", id.TMDB)
		if id.Kind == model.KindEpisode {
			u = fmt.Sprintf("https://www.themoviedb.org/tv/%d", id.TMDB)
			if ep {
				u += fmt.Sprintf("/season/%d/episode/%d", id.Season, id.Episode)
			}
		}
		links = append(links, Link{Site: "tmdb", Name: "TMDB", URL: u})
	}
	kind := "movie"
	if id.Kind == model.KindEpisode {
		kind = "show"
	}
	page := func(site string) (string, bool) {
		u, ok := matches[site]
		if ok && u == "" {
			u = KnownPage(site, id)
		}
		return u, ok
	}
	if u, ok := page("trakt"); ok {
		if u == "" && id.TMDB != 0 {
			// Trakt has it but its page's name is not known yet. The link is
			// relative to the dashboard (at home /, through misala.tv
			// /c/<id>/): MiSalaTV finds the page when it is opened (openTrakt).
			u = fmt.Sprintf("api/v1/open/trakt?type=%s&tmdb=%d", kind, id.TMDB)
			if ep {
				u += fmt.Sprintf("&s=%d&e=%d", id.Season, id.Episode)
			}
		}
		if u != "" {
			links = append(links, Link{Site: "trakt", Name: "Trakt", URL: u})
		}
	}
	if u, ok := page("simkl"); ok {
		switch { // Simkl's own redirect to the page
		case u != "":
		case id.TMDB != 0:
			u = fmt.Sprintf("https://api.simkl.com/redirect?to=Simkl&tmdb=%d&type=%s", id.TMDB, kind)
		case id.IMDb != "":
			u = "https://api.simkl.com/redirect?to=Simkl&imdb=" + id.IMDb
		}
		if u != "" {
			links = append(links, Link{Site: "simkl", Name: "Simkl", URL: u})
		}
	}
	return links
}

// KnownPage is a title's page on Trakt or Simkl when one of their answers
// has named it, "" when not.
func KnownPage(site string, id model.Identity) string {
	kind := "movie"
	if id.Kind == model.KindEpisode {
		kind = "show"
	}
	switch site {
	case "trakt":
		return trakt.KnownPage(kind, id.TMDB, id.Season, id.Episode)
	case "simkl":
		return simkl.KnownPage(kind, id.TMDB, id.Season, id.Episode)
	}
	return ""
}
