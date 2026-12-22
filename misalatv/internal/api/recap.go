package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Recap is a year of TV in a few numbers, to look back on and share.
type Recap struct {
	Year       int            `json:"year"`
	From       *time.Time     `json:"from,omitempty"` // the first session counted (MiSalaTV may be newer than the year)
	Hours      float64        `json:"hours"`
	Days       int            `json:"days"` // days with something watched
	Movies     Count          `json:"movies"`
	Episodes   Count          `json:"episodes"`
	Shows      int            `json:"shows"`
	TopShows   []ShowHours    `json:"top_shows"`
	TopMovies  []RecapMovie   `json:"top_movies"` // the ones you spent most time with
	Services   []ServiceHours `json:"services"`
	BusiestDay *RecapDay      `json:"busiest_day,omitempty"`
	Month      *RecapMonth    `json:"busiest_month,omitempty"`
	Streak     int            `json:"streak"`    // most days in a row
	PeakHour   *int           `json:"peak_hour"` // the hour you most often press play (0–23)
}

type RecapMovie struct {
	TMDB   int     `json:"tmdb"`
	Title  string  `json:"title"`
	Year   int     `json:"year,omitempty"`
	Poster string  `json:"poster,omitempty"`
	Hours  float64 `json:"hours"`
}

type RecapDay struct {
	Date   string  `json:"date"` // YYYY-MM-DD
	Hours  float64 `json:"hours"`
	Titles int     `json:"titles"`
}

type RecapMonth struct {
	Month int     `json:"month"` // 1–12
	Hours float64 `json:"hours"`
}

// tvDay is the day a session belongs to: a night that runs past midnight
// is still the evening it started (before 5 am counts as the day before).
func tvDay(t time.Time) time.Time {
	t = t.Local().Add(-5 * time.Hour)
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func (a *API) recap(w http.ResponseWriter, r *http.Request) {
	year := a.now().Year()
	if y := r.URL.Query().Get("year"); y != "" {
		n, err := strconv.Atoi(y)
		if err != nil || n < 2000 || n > 2100 {
			badRequest(w, "year: like 2026")
			return
		}
		year = n
	}
	from := time.Date(year, 1, 1, 5, 0, 0, 0, time.Local)
	to := time.Date(year+1, 1, 1, 5, 0, 0, 0, time.Local)
	ps, err := a.loadWatched(r.Context(), from)
	if err != nil {
		a.fail(w, err)
		return
	}
	rc := Recap{Year: year, TopShows: []ShowHours{}, TopMovies: []RecapMovie{}, Services: []ServiceHours{}}
	var total, movies, episodes time.Duration
	svc := map[string]*ServiceHours{}
	shows := map[int]*ShowHours{}
	showDur := map[int]time.Duration{}
	films := map[string]*RecapMovie{}
	filmDur := map[string]time.Duration{}
	days := map[time.Time]time.Duration{}
	dayTitles := map[time.Time]map[string]bool{}
	months := map[int]time.Duration{}
	hourCount := map[int]int{}
	seen := map[string]bool{}
	for _, p := range ps {
		at := p.sess.StartedAt
		if !at.Before(to) || len(p.items) == 0 && p.sess.Played < 5*time.Minute {
			continue // a peek at an app is not watching
		}
		if rc.From == nil || at.Before(*rc.From) {
			t := at
			rc.From = &t
		}
		d := p.sess.Played
		total += d
		day := tvDay(at)
		days[day] += d
		months[int(day.Month())] += d
		hourCount[at.Local().Hour()]++
		info := ServiceOf(p.sess.App.ID, p.sess.App.Name)
		if svc[info.Key] == nil {
			svc[info.Key] = &ServiceHours{ServiceInfo: info}
		}
		svc[info.Key].Hours += d.Hours()
		if dayTitles[day] == nil {
			dayTitles[day] = map[string]bool{}
		}
		if len(p.items) == 0 {
			continue
		}
		share := d / time.Duration(len(p.items))
		for _, it := range p.items {
			key := fmt.Sprintf("%s|%d|%s|%d|%d|%d", it.Kind, it.TMDB, it.Title, it.Year, it.Season, it.Episode)
			first := !seen[key]
			seen[key] = true
			dayTitles[day][key] = true
			if it.Kind == model.KindMovie {
				movies += share
				if first {
					rc.Movies.N++
				}
				f := films[key]
				if f == nil {
					f = &RecapMovie{TMDB: it.TMDB, Title: it.Title, Year: it.Year, Poster: it.Poster}
					films[key] = f
				}
				filmDur[key] += share
				continue
			}
			episodes += share
			if first {
				rc.Episodes.N++
			}
			if it.TMDB == 0 {
				continue
			}
			sh := shows[it.TMDB]
			if sh == nil {
				sh = &ShowHours{TMDB: it.TMDB, Title: it.Title, Poster: it.Poster}
				shows[it.TMDB] = sh
			}
			if first {
				sh.Episodes++
			}
			if sh.Poster == "" {
				sh.Poster = it.Poster
			}
			showDur[it.TMDB] += share
		}
	}
	rc.Hours, rc.Movies.Hours, rc.Episodes.Hours = hours(total), hours(movies), hours(episodes)
	rc.Shows = len(shows)
	for id, sh := range shows {
		sh.Hours = hours(showDur[id])
		rc.TopShows = append(rc.TopShows, *sh)
	}
	sort.Slice(rc.TopShows, func(i, j int) bool {
		if rc.TopShows[i].Hours != rc.TopShows[j].Hours {
			return rc.TopShows[i].Hours > rc.TopShows[j].Hours
		}
		return rc.TopShows[i].TMDB < rc.TopShows[j].TMDB
	})
	if len(rc.TopShows) > 5 {
		rc.TopShows = rc.TopShows[:5]
	}
	for key, f := range films {
		f.Hours = hours(filmDur[key])
		rc.TopMovies = append(rc.TopMovies, *f)
	}
	sort.Slice(rc.TopMovies, func(i, j int) bool {
		if rc.TopMovies[i].Hours != rc.TopMovies[j].Hours {
			return rc.TopMovies[i].Hours > rc.TopMovies[j].Hours
		}
		return rc.TopMovies[i].Title < rc.TopMovies[j].Title
	})
	if len(rc.TopMovies) > 5 {
		rc.TopMovies = rc.TopMovies[:5]
	}
	for _, s := range svc {
		s.Hours = hours(time.Duration(s.Hours * float64(time.Hour)))
		if s.Hours > 0 {
			rc.Services = append(rc.Services, *s)
		}
	}
	sort.Slice(rc.Services, func(i, j int) bool { return rc.Services[i].Hours > rc.Services[j].Hours })

	var dayList []time.Time
	for d, dur := range days {
		if dur > 0 {
			dayList = append(dayList, d)
		}
	}
	sort.Slice(dayList, func(i, j int) bool { return dayList[i].Before(dayList[j]) })
	rc.Days = len(dayList)
	run := 0
	var bestDay time.Time
	for i, d := range dayList {
		if i > 0 && d.Sub(dayList[i-1]) <= 25*time.Hour { // a DST day is 23 or 25 hours
			run++
		} else {
			run = 1
		}
		rc.Streak = max(rc.Streak, run)
		if bestDay.IsZero() || days[d] > days[bestDay] {
			bestDay = d
		}
	}
	if !bestDay.IsZero() {
		rc.BusiestDay = &RecapDay{Date: bestDay.Format("2006-01-02"), Hours: hours(days[bestDay]), Titles: len(dayTitles[bestDay])}
	}
	bestMonth := 0
	for m := 1; m <= 12; m++ {
		if months[m] > 0 && (bestMonth == 0 || months[m] > months[bestMonth]) {
			bestMonth = m
		}
	}
	if bestMonth > 0 {
		rc.Month = &RecapMonth{Month: bestMonth, Hours: hours(months[bestMonth])}
	}
	best := -1
	for h := 0; h < 24; h++ {
		if hourCount[h] > 0 && (best < 0 || hourCount[h] > hourCount[best]) {
			best = h
		}
	}
	if best >= 0 {
		rc.PeakHour = &best
	}
	writeJSON(w, rc)
}
