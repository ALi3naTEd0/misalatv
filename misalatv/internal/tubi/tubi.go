// Package tubi reads what Tubi's site says of a title, by the number its TV
// app publishes with what plays. The app names an episode ("S01:E01 -
// Jennifer and Ron/Jill") and never its show; the title's public page, open
// to anyone with no account, has the show, the exact length and, for films,
// the IMDb id.
package tubi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// App is the TV app's package.
const App = "com.tubitv"

const (
	site    = "https://tubitv.com"
	maxPage = 4 << 20
	timeout = 8 * time.Second
	keep    = 24 * time.Hour  // a page read, or a number the site does not know
	again   = 5 * time.Minute // after the site did not answer
	most    = 200             // pages remembered
)

// Title is what a title's page says.
type Title struct {
	Film   bool
	Name   string // as the app publishes it: "S01:E01 - Jennifer and Ron/Jill", or the film's
	Show   string // the episode's show
	IMDb   string // the film's id, when the page gives it
	Length time.Duration
}

// Is reports whether the page is of what the app says is playing. When Tubi
// goes on to the next episode by itself it publishes the new name and keeps
// the old number, so the number alone proves nothing.
func (t *Title) Is(name string) bool {
	return t != nil && fold(t.Name) != "" && fold(t.Name) == fold(name)
}

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Site reads the pages and remembers them. The zero value works.
type Site struct {
	URL     string // "" = https://tubitv.com
	HTTP    *http.Client
	Version string // in the User-Agent

	mu   sync.Mutex
	seen map[int64]page
}

type page struct {
	title *Title
	until time.Time
}

// Title is what the site says of a number: nil when it does not know it, or
// did not answer (then it is asked again minutes later, with the error only
// the first time).
func (s *Site) Title(ctx context.Context, id int64) (*Title, error) {
	if id <= 0 {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.seen[id]; ok && time.Now().Before(p.until) {
		return p.title, nil
	}
	t, err := s.read(ctx, id)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if s.seen == nil || len(s.seen) >= most {
		s.seen = map[int64]page{}
	}
	wait := keep
	if err != nil {
		wait = again
	}
	s.seen[id] = page{t, time.Now().Add(wait)}
	return t, err
}

func (s *Site) read(ctx context.Context, id int64) (*Title, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	base := s.URL
	if base == "" {
		base = site
	}
	// a film's number is sent on from here to its own page
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/tv-shows/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MiSalaTV/"+s.Version+" (https://github.com/ALi3naTEd0/misalatv)")
	c := s.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("tubitv.com: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	t := parse(string(b))
	if t == nil {
		return nil, errors.New("tubitv.com: the page says no title")
	}
	return t, nil
}

var (
	reData   = regexp.MustCompile(`(?s)<script[^>]*application/ld\+json[^>]*>(.*?)</script>`)
	reOG     = regexp.MustCompile(`<meta[^>]*property="og:title"[^>]*content="([^"]*)"`)
	reIMDb   = regexp.MustCompile(`imdb\.com/title/(tt\d+)`)
	reLength = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)
)

type node struct {
	Type     string `json:"@type"`
	Name     string `json:"name"`
	Duration string `json:"duration"`
	// SameAs is a list on Tubi's pages; schema.org allows one alone too.
	SameAs json.RawMessage `json:"sameAs"`
}

// parse reads the page's own data (schema.org). It names the episode and not
// its show, which is what its sharing title has before the episode's name.
func parse(p string) *Title {
	for _, m := range reData.FindAllStringSubmatch(p, -1) {
		var d struct {
			Graph []json.RawMessage `json:"@graph"`
		}
		if json.Unmarshal([]byte(m[1]), &d) != nil {
			continue
		}
		for _, raw := range d.Graph {
			var n node
			if json.Unmarshal(raw, &n) != nil || n.Name == "" {
				continue // a node of another shape
			}
			t := &Title{Name: n.Name, Length: length(n.Duration)}
			switch n.Type {
			case "Movie":
				t.Film = true
				if m := reIMDb.FindSubmatch(n.SameAs); m != nil {
					t.IMDb = string(m[1])
				}
				return t
			case "TVEpisode":
				if og := reOG.FindStringSubmatch(p); og != nil {
					if show, ok := strings.CutSuffix(html.UnescapeString(og[1]), n.Name); ok {
						t.Show = strings.TrimSpace(show)
					}
				}
				return t
			}
		}
	}
	return nil
}

func length(s string) time.Duration {
	m := reLength.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n := func(i int) time.Duration { v, _ := strconv.Atoi(m[i]); return time.Duration(v) }
	return n(1)*time.Hour + n(2)*time.Minute + n(3)*time.Second
}
