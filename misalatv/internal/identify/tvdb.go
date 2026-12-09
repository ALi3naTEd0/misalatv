package identify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// TVDB is a small client for TheTVDB's v4 API, for what TMDB does not have
// yet: the length of each episode of a show new on a service. The key is
// MiSalaTV's own (DefaultTVDBKey) or yours, with the PIN a subscriber key
// needs.
type TVDB struct {
	Key     string
	PIN     string
	BaseURL string       // "" = https://api4.thetvdb.com/v4; tests point it at httptest
	HTTP    *http.Client // nil = a client with a 20 s timeout

	mu      sync.Mutex
	token   string
	tokenAt time.Time
}

// DefaultTVDBKey is MiSalaTV's own TheTVDB key, put into release builds at
// compile time from a CI secret, like DefaultKey for TMDB. MISALATV_TVDB_KEY
// overrides it (your own key).
var DefaultTVDBKey string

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

// EpisodeRuntime is an episode's length in minutes on TheTVDB, by the show's
// TVDB id and the episode's number in the default (aired) order: 0 when
// TheTVDB has none.
func (c *TVDB) EpisodeRuntime(ctx context.Context, series, season, episode int) (int, error) {
	if c.Key == "" || series <= 0 {
		return 0, nil
	}
	tok, err := c.login(ctx)
	if err != nil {
		return 0, err
	}
	q := url.Values{"page": {"0"}, "season": {fmt.Sprint(season)}, "episodeNumber": {fmt.Sprint(episode)}}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/series/%d/episodes/default?%s", c.base(), series, q.Encode()), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := c.client().Do(req)
	if err != nil {
		return 0, fmt.Errorf("identify: TheTVDB: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return 0, nil
	case http.StatusUnauthorized:
		c.mu.Lock()
		c.token = "" // log in again next time
		c.mu.Unlock()
		return 0, ErrTVDBKey
	default:
		return 0, fmt.Errorf("identify: TheTVDB: %s", resp.Status)
	}
	var out struct {
		Data struct {
			Episodes []struct {
				Season  int  `json:"seasonNumber"`
				Number  int  `json:"number"`
				Runtime *int `json:"runtime"`
			} `json:"episodes"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, fmt.Errorf("identify: TheTVDB: %w", err)
	}
	for _, e := range out.Data.Episodes {
		if e.Season == season && e.Number == episode && e.Runtime != nil {
			return *e.Runtime, nil
		}
	}
	return 0, nil
}
