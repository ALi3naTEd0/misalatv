package identify

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Look is how a title presents itself on a TV screen: its logo, a backdrop
// large enough to fill the screen, and the facts under the title.
type Look struct {
	Logo     string // its title as drawn, a PNG with no background; "" if none
	Backdrop string
	Plain    string // a poster with no words on it, for a tall picture that writes the title itself; "" if none
	Overview string // whole, unlike Title.Overview
	Genres   []string
	Rating   float64 // TMDB's, 0 with too few votes to mean anything
	Year     int
	Runtime  int // minutes, films
	Seasons  int // shows
}

// LookCatalog also knows how a title looks. *TMDB is one.
type LookCatalog interface {
	Look(ctx context.Context, k Kind, id int) (Look, error)
}

// Image sizes for a TV: logos are drawn at most 340 dp wide.
const (
	logoBase = "https://image.tmdb.org/t/p/w500"
	wideBase = "https://image.tmdb.org/t/p/w1280"
)

// fewVotes: below this many, a rating says little.
const fewVotes = 10

// Look returns how a title looks, in one request.
func (c *TMDB) Look(ctx context.Context, k Kind, id int) (Look, error) {
	lang := "en"
	if len(c.Language) >= 2 {
		lang = strings.ToLower(c.Language[:2])
	}
	var r struct {
		listing
		Genres []struct{ Name string }
		Votes  int     `json:"vote_count"`
		Vote   float64 `json:"vote_average"`
		Images struct {
			Logos []struct {
				Path string  `json:"file_path"`
				Lang string  `json:"iso_639_1"`
				Vote float64 `json:"vote_average"`
			}
			Posters []struct {
				Path string  `json:"file_path"`
				Lang string  `json:"iso_639_1"`
				Vote float64 `json:"vote_average"`
			}
		}
	}
	if err := c.get(ctx, fmt.Sprintf("/%s/%d", k, id), url.Values{
		"append_to_response":     {"images"},
		"include_image_language": {lang + ",en,null"},
	}, &r); err != nil {
		return Look{}, err
	}
	t := r.title(k)
	l := Look{Overview: r.Overview, Year: t.Year}
	if k == Movie {
		l.Runtime = t.Runtime
	}
	for _, s := range t.Seasons {
		if s.Number > 0 && s.Episodes > 0 {
			l.Seasons++
		}
	}
	if r.BackdropPath != "" {
		l.Backdrop = wideBase + r.BackdropPath
	}
	for _, g := range r.Genres {
		l.Genres = append(l.Genres, g.Name)
	}
	if r.Votes >= fewVotes {
		l.Rating = r.Vote
	}
	// your language's logo, then the English one, then one with no language
	rank := map[string]int{"": 1, "en": 2}
	rank[lang] = 3
	best, vote := 0, -1.0
	for _, g := range r.Images.Logos {
		// the TV draws pictures, not SVG
		if !strings.HasSuffix(strings.ToLower(g.Path), ".png") {
			continue
		}
		if n := rank[g.Lang]; n > best || n == best && n > 0 && g.Vote > vote {
			best, vote, l.Logo = n, g.Vote, logoBase+g.Path
		}
	}
	vote = -1
	for _, g := range r.Images.Posters {
		if g.Lang == "" && g.Path != "" && g.Vote > vote {
			vote, l.Plain = g.Vote, wideBase+g.Path
		}
	}
	return l, nil
}
