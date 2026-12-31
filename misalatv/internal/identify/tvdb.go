package identify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TVDB is a small client for TheTVDB's v4 API, for what TMDB does not have
// yet: the length of each episode of a show new on a service. With your own
// key (and the PIN a subscriber key needs) it asks TheTVDB; without one it
// asks Relay, MiSalaTV's cloud, which holds MiSalaTV's key and answers only
// the length.
type TVDB struct {
	Key     string
	PIN     string
	Relay   string       // MiSalaTV's cloud, e.g. https://misalatv-api.….workers.dev
	BaseURL string       // "" = https://api4.thetvdb.com/v4; tests point it at httptest
	HTTP    *http.Client // nil = a client with a 20 s timeout

	mu      sync.Mutex
	token   string
	tokenAt time.Time
}

// ErrTVDBKey means TheTVDB refused the key or the PIN.
var ErrTVDBKey = errors.New("identify: TheTVDB rejected the API key")

func (c *TVDB) base() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return "https://api4.thetvdb.com/v4"
}

func (c *TVDB) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// login gets a token, kept for 25 days (TheTVDB's last a month).
func (c *TVDB) login(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Since(c.tokenAt) < 25*24*time.Hour {
		return c.token, nil
	}
	body := map[string]string{"apikey": c.Key}
	if c.PIN != "" {
		body["pin"] = c.PIN
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", c.base()+"/login", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("identify: TheTVDB login: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", ErrTVDBKey
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("identify: TheTVDB login: %s", resp.Status)
	}
	var out struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Data.Token == "" {
		return "", fmt.Errorf("identify: TheTVDB login: no token (%v)", err)
	}
	c.token, c.tokenAt = out.Data.Token, time.Now()
	return c.token, nil
}

// EpisodeRuntime is an episode's length in minutes on TheTVDB: 0 when
// TheTVDB has none.
func (c *TVDB) EpisodeRuntime(ctx context.Context, series, season, episode int) (int, error) {
	f, err := c.Episode(ctx, series, season, episode)
	return f.Runtime, err
}

// Episode is an episode's length and name on TheTVDB, by the show's TVDB id
// and the episode's number in the default (aired) order.
func (c *TVDB) Episode(ctx context.Context, series, season, episode int) (EpisodeFacts, error) {
	if series <= 0 {
		return EpisodeFacts{}, nil
	}
	if c.Key == "" {
		return c.viaRelay(ctx, series, season, episode)
	}
	tok, err := c.login(ctx)
	if err != nil {
		return EpisodeFacts{}, err
	}
	q := url.Values{"page": {"0"}, "season": {fmt.Sprint(season)}, "episodeNumber": {fmt.Sprint(episode)}}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/series/%d/episodes/default?%s", c.base(), series, q.Encode()), nil)
	if err != nil {
		return EpisodeFacts{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := c.client().Do(req)
	if err != nil {
		return EpisodeFacts{}, fmt.Errorf("identify: TheTVDB: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return EpisodeFacts{}, nil
	case http.StatusUnauthorized:
		c.mu.Lock()
		c.token = "" // log in again next time
		c.mu.Unlock()
		return EpisodeFacts{}, ErrTVDBKey
	default:
		return EpisodeFacts{}, fmt.Errorf("identify: TheTVDB: %s", resp.Status)
	}
	var out struct {
		Data struct {
			Episodes []struct {
				Season  int    `json:"seasonNumber"`
				Number  int    `json:"number"`
				Runtime *int   `json:"runtime"`
				Name    string `json:"name"`
			} `json:"episodes"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return EpisodeFacts{}, fmt.Errorf("identify: TheTVDB: %w", err)
	}
	for _, e := range out.Data.Episodes {
		if e.Season == season && e.Number == episode {
			f := EpisodeFacts{Name: e.Name}
			if e.Runtime != nil {
				f.Runtime = *e.Runtime
			}
			return f, nil
		}
	}
	return EpisodeFacts{}, nil
}

// viaRelay asks MiSalaTV's cloud, which asks TheTVDB once per episode for
// everyone: only the show's TVDB id and the episode's numbers are sent.
func (c *TVDB) viaRelay(ctx context.Context, series, season, episode int) (EpisodeFacts, error) {
	if c.Relay == "" {
		return EpisodeFacts{}, nil
	}
	q := url.Values{"series": {fmt.Sprint(series)}, "season": {fmt.Sprint(season)}, "episode": {fmt.Sprint(episode)}}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.Relay, "/")+"/tvdb/runtime?"+q.Encode(), nil)
	if err != nil {
		return EpisodeFacts{}, err
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return EpisodeFacts{}, fmt.Errorf("identify: misala.tv cloud: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return EpisodeFacts{}, fmt.Errorf("identify: misala.tv cloud: %s", resp.Status)
	}
	var out struct {
		Runtime *int   `json:"runtime"`
		Name    string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return EpisodeFacts{}, fmt.Errorf("identify: misala.tv cloud: %w", err)
	}
	f := EpisodeFacts{Name: out.Name}
	if out.Runtime != nil {
		f.Runtime = *out.Runtime
	}
	return f, nil
}
