package identify

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Facts is what "More info" tells about a title: who made it, who is in it
// and where it comes from.
type Facts struct {
	Overview  string // whole
	Directors []string
	Creators  []string // shows
	Writers   []string // films
	Cast      []Person
	Genres    []string
	Countries []string // ISO codes
	Language  string   // the original one, an ISO code
	Original  string   // the original title, "" when it is the same
	Rated     string   // its age rating in the country asked for, or the US one
	Networks  []string // shows
	Released  string   // YYYY-MM-DD
	Runtime   int      // minutes, films
	Seasons   int      // shows
	Episodes  int
	Ended     bool    // a show with no more to come
	Rating    float64 // TMDB's, 0 with too few votes to mean anything
}

// Person is someone in a title's cast.
type Person struct {
	Name  string
	Role  string // "" for someone who is there as themselves
	Photo string
}

// FactsCatalog also knows who made a title. *TMDB is one.
type FactsCatalog interface {
	Facts(ctx context.Context, k Kind, id int, region string) (Facts, error)
}

const (
	photoBase = "https://image.tmdb.org/t/p/w185"
	maxCast   = 8
	maxCrew   = 3
)

// role is a character as shown: TMDB writes "Self" for who appears as
// themselves, as in a documentary, often with what they are after it.
func role(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"Self", "Himself", "Herself", "Themselves", "Themself"} {
		if r, ok := strings.CutPrefix(s, p); ok && (r == "" || strings.ContainsRune(" -–(,", rune(r[0]))) {
			return strings.Trim(r, " -–(),")
		}
	}
	return s
}

func addName(list []string, name string) []string {
	if name == "" || len(list) >= maxCrew || slices.Contains(list, name) {
		return list
	}
	return append(list, name)
}

// Facts returns who made a title and what it is, in one request.
func (c *TMDB) Facts(ctx context.Context, k Kind, id int, region string) (Facts, error) {
	type actor struct {
		Name      string
		Character string
		Photo     string `json:"profile_path"`
		Roles     []struct{ Character string }
	}
	type crew struct {
		Name string
		Job  string
		Jobs []struct {
			Job      string
			Episodes int `json:"episode_count"`
		}
	}
	type credits struct {
		Cast []actor
		Crew []crew
	}
	var r struct {
		listing
		Genres    []struct{ Name string }
		Votes     int     `json:"vote_count"`
		Vote      float64 `json:"vote_average"`
		Status    string
		Language  string                  `json:"original_language"`
		CreatedBy []struct{ Name string } `json:"created_by"`
		Networks  []struct{ Name string }
		Origin    []string `json:"origin_country"`
		Countries []struct {
			Code string `json:"iso_3166_1"`
		} `json:"production_countries"`
		Credits    credits
		Aggregate  credits `json:"aggregate_credits"`
		FilmRating struct {
			Results []struct {
				Country string                           `json:"iso_3166_1"`
				Dates   []struct{ Certification string } `json:"release_dates"`
			}
		} `json:"release_dates"`
		ShowRating struct {
			Results []struct {
				Country string `json:"iso_3166_1"`
				Rating  string
			}
		} `json:"content_ratings"`
	}
	more := "credits,release_dates"
	if k == Show {
		more = "aggregate_credits,content_ratings"
	}
	if err := c.get(ctx, fmt.Sprintf("/%s/%d", k, id), url.Values{"append_to_response": {more}}, &r); err != nil {
		return Facts{}, err
	}
	t := r.title(k)
	f := Facts{Overview: r.Overview, Language: r.Language, Ended: r.Status == "Ended" || r.Status == "Canceled"}
	if t.OriginalTitle != t.Title {
		f.Original = t.OriginalTitle
	}
	for _, g := range r.Genres {
		f.Genres = append(f.Genres, g.Name)
	}
	if r.Votes >= fewVotes {
		f.Rating = r.Vote
	}
	rated := map[string]string{}
	cr := r.Credits
	if k == Movie {
		f.Runtime, f.Released = t.Runtime, r.ReleaseDate
		for _, x := range r.Countries {
			f.Countries = append(f.Countries, x.Code)
		}
		for _, x := range r.FilmRating.Results {
			for _, d := range x.Dates {
				if d.Certification != "" && rated[x.Country] == "" {
					rated[x.Country] = d.Certification
				}
			}
		}
		for _, x := range cr.Crew {
			switch x.Job {
			case "Director":
				f.Directors = addName(f.Directors, x.Name)
			case "Screenplay", "Writer":
				f.Writers = addName(f.Writers, x.Name)
			}
		}
	} else {
		cr = r.Aggregate
		f.Released, f.Countries = r.FirstAirDate, r.Origin
		for _, s := range t.Seasons {
			if s.Number > 0 && s.Episodes > 0 {
				f.Seasons++
				f.Episodes += s.Episodes
			}
		}
		for _, x := range r.Networks {
			f.Networks = addName(f.Networks, x.Name)
		}
		for _, x := range r.ShowRating.Results {
			rated[x.Country] = x.Rating
		}
		for _, x := range r.CreatedBy {
			f.Creators = addName(f.Creators, x.Name)
		}
		// who directed the most of it
		type did struct {
			name string
			n    int
		}
		var dirs []did
		for _, x := range cr.Crew {
			for _, j := range x.Jobs {
				if j.Job == "Director" {
					dirs = append(dirs, did{x.Name, j.Episodes})
				}
			}
		}
		slices.SortStableFunc(dirs, func(a, b did) int { return b.n - a.n })
		for _, d := range dirs {
			f.Directors = addName(f.Directors, d.name)
		}
	}
	if f.Rated = rated[region]; f.Rated == "" {
		f.Rated = rated["US"]
	}
	for _, x := range cr.Cast {
		if len(f.Cast) == maxCast {
			break
		}
		p := Person{Name: x.Name, Role: role(x.Character)}
		if len(x.Roles) > 0 {
			p.Role = role(x.Roles[0].Character)
		}
		if x.Photo != "" {
			p.Photo = photoBase + x.Photo
		}
		f.Cast = append(f.Cast, p)
	}
	return f, nil
}
