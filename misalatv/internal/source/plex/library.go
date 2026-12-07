package plex

import (
	"context"
	"fmt"
	"time"
)

// Library is every movie and show on the server's libraries this account
// can see, by TMDB ID ("movie:603", "show:1396"): what you can already
// watch on Plex.
func (c *Client) Library(ctx context.Context) (map[string]bool, error) {
	var secs struct {
		Directory []struct {
			Key  string `json:"key"`
			Type string `json:"type"`
		} `json:"Directory"`
	}
	if err := c.get(ctx, "/library/sections", &secs); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, d := range secs.Directory {
		if d.Type != "movie" && d.Type != "show" {
			continue
		}
		var all struct {
			Metadata []metadata `json:"Metadata"`
		}
		if err := c.getWithin(ctx, 2*time.Minute, "/library/sections/"+d.Key+"/all?includeGuids=1", &all); err != nil {
			return nil, err
		}
		for _, m := range all.Metadata {
			if tmdb, _, _ := m.ids(); tmdb != 0 && (m.Type == "movie" || m.Type == "show") {
				out[fmt.Sprintf("%s:%d", m.Type, tmdb)] = true
			}
		}
	}
	return out, nil
}
