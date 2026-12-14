package netflix

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var reLD = regexp.MustCompile(`(?s)<script[^>]*type="application/ld\+json"[^>]*>(.*?)</script>`)

// public is what the title's own page on netflix.com says, open to anyone:
// its English name and, for a film, its year. It is asked without your
// session, once per title, when the account's answers name it blank.
func (c *Client) public(ctx context.Context, id int64) (name string, year int, err error) {
	c.mu.Lock()
	if v, ok := c.pages[id]; ok {
		c.mu.Unlock()
		return v.Title, v.Year, nil
	}
	c.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/title/%d", c.base(), id), nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "MiSalaTV")
	req.Header.Set("Accept-Language", "en")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 25 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("netflix: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("netflix: HTTP %d on the page of %d", resp.StatusCode, id)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", 0, err
	}
	var ld struct {
		Type    string `json:"@type"`
		Name    string `json:"name"`
		Created string `json:"dateCreated"` // "2023-5-16"
	}
	m := reLD.FindSubmatch(b)
	if m == nil || json.Unmarshal(m[1], &ld) != nil || strings.TrimSpace(ld.Name) == "" {
		return "", 0, fmt.Errorf("netflix: the page of %d names nothing", id)
	}
	v := &Video{Title: strings.TrimSpace(ld.Name)}
	if ld.Type == "Movie" { // a series' date may be its last season's
		y, _, _ := strings.Cut(ld.Created, "-")
		v.Year, _ = strconv.Atoi(y)
	}
	c.mu.Lock()
	if c.pages == nil {
		c.pages = map[int64]*Video{}
	}
	c.pages[id] = v
	c.mu.Unlock()
	return v.Title, v.Year, nil
}

// nameOf is a title's name and year: the metadata's, the viewing activity's,
// or its public page's when Netflix names it blank in both (" ", seen
// 2026-12-13).
func (c *Client) nameOf(ctx context.Context, md *Video, id int64, activity string) (string, int, error) {
	if n := strings.TrimSpace(md.Title); n != "" {
		return n, md.Year, nil
	}
	if n := strings.TrimSpace(activity); n != "" {
		return n, md.Year, nil
	}
	n, year, err := c.public(ctx, id)
	if md.Year != 0 {
		year = md.Year
	}
	return n, year, err
}
