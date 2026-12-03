package plex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/sink"
)

// discoverURL is Plex's own service for an account's watchlist.
const discoverURL = "https://discover.provider.plex.tv"

// Name implements sink.Lister.
func (c *Client) Name() string { return "plex" }

// Watchlist implements sink.Lister: the movies and shows on your Plex
// watchlist (read only), with IDs from Plex's own match.
func (c *Client) Watchlist(ctx context.Context) ([]sink.Wanted, error) {
	base := discoverURL
	if c.ProviderURL != "" {
		base = c.ProviderURL
	}
	var out []sink.Wanted
	for start := 0; start < 1000; start += 100 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("%s/library/sections/watchlist/all?X-Plex-Container-Start=%d&X-Plex-Container-Size=100", base, start), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Plex-Token", c.Token)
		hc := c.HTTP
		if hc == nil {
			hc = &http.Client{Timeout: 20 * time.Second}
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, fmt.Errorf("plex watchlist: %w", err)
		}
		var w struct {
			MediaContainer struct {
				TotalSize int        `json:"totalSize"`
				Metadata  []metadata `json:"Metadata"`
			}
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("plex watchlist: HTTP %d", resp.StatusCode)
		}
		err = json.NewDecoder(resp.Body).Decode(&w)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("plex watchlist: %w", err)
		}
		for _, m := range w.MediaContainer.Metadata {
			kind := "movie"
			if m.Type == "show" {
				kind = "show"
			} else if m.Type != "movie" {
				continue
			}
			x := sink.Wanted{Kind: kind, Title: m.Title, Year: m.Year}
			if md, err := c.provider(ctx, m.GUID); err == nil && md != nil {
				x.TMDB, _, x.IMDb = md.ids()
			}
			out = append(out, x)
		}
		if len(w.MediaContainer.Metadata) < 100 || start+100 >= w.MediaContainer.TotalSize {
			break
		}
	}
	return out, nil
}
