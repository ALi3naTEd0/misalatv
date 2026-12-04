package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/identify"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, c := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(c))
	}
	zw.Close()
	return b.Bytes()
}

func TestLetterboxdZip(t *testing.T) {
	data := zipOf(t, map[string]string{
		"letterboxd-x/diary.csv":   "Date,Name,Year,Letterboxd URI,Rating,Rewatch,Tags,Watched Date\n2024-01-03,Heat,1995,https://boxd.it/a,4.5,,,2024-01-02\n2024-02-01,Heat,1995,https://boxd.it/b,5,Yes,,2024-02-01\n",
		"letterboxd-x/watched.csv": "Date,Name,Year,Letterboxd URI\n2023-05-01,Heat,1995,https://boxd.it/x\n2023-05-02,Alien,1979,https://boxd.it/y\n",
		"letterboxd-x/ratings.csv": "Date,Name,Year,Letterboxd URI,Rating\n2024-02-01,Heat,1995,https://boxd.it/x,5\n2023-05-02,Alien,1979,https://boxd.it/y,3.5\n",
	})
	p, err := Parse("letterboxd-x-2026.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "letterboxd" {
		t.Fatalf("source %q", p.Source)
	}
	var viewings, ratings int
	for _, r := range p.Rows {
		if r.Watched {
			viewings++
		} else {
			ratings++
		}
		if r.Kind != "movie" {
			t.Errorf("kind %q", r.Kind)
		}
	}
	// Heat twice in the diary, Alien only marked watched; Heat in watched.csv is the same film
	if viewings != 3 || ratings != 2 {
		t.Fatalf("viewings %d ratings %d: %+v", viewings, ratings, p.Rows)
	}
}

func TestIMDbRatings(t *testing.T) {
	csv := "Const,Your Rating,Date Rated,Title,Original Title,URL,Title Type,IMDb Rating,Runtime (mins),Year,Genres,Num Votes,Release Date,Directors\n" +
		"tt0113277,9,2024-01-02,Heat,Heat,https://www.imdb.com/title/tt0113277,Movie,8.3,170,1995,Crime,1,1995-12-15,Michael Mann\n" +
		"tt0903747,10,2024-03-04,Breaking Bad,Breaking Bad,https://www.imdb.com/title/tt0903747,TV Series,9.5,49,2008,Drama,1,2008-01-20,\n"
	p, err := Parse("ratings.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "imdb" || len(p.Rows) != 2 {
		t.Fatalf("%+v", p)
	}
	if p.Rows[0].IMDb != "tt0113277" || p.Rows[0].Rating != 9 || p.Rows[0].Kind != "movie" || p.Rows[1].Kind != "show" {
		t.Fatalf("%+v", p.Rows)
	}
	list := strings.Replace(csv, "Your Rating", "Position", 1)
	if _, err := Parse("watchlist.csv", []byte(list)); err == nil || !strings.Contains(err.Error(), "list") {
		t.Fatalf("an IMDb list is not history: %v", err)
	}
}

func TestTVTime(t *testing.T) {
	data := zipOf(t, map[string]string{
		"tracking-prod-records-v2.csv": "key,s_id,series_name,season_number,episode_number,created_at\n" +
			"watch-episode-1,81189,Breaking Bad,1,1,2020-01-01 20:00:00\n" +
			"rewatch-episode-2,81189,Breaking Bad,1,2,2020-01-02 20:00:00\n" +
			"user-series-81189,81189,Breaking Bad,,,2020-01-01 19:00:00\n",
	})
	p, err := Parse("tvtime.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "tvtime" || len(p.Rows) != 2 {
		t.Fatalf("%+v", p)
	}
	if r := p.Rows[1]; r.Kind != "episode" || r.TVDB != "81189" || r.Season != 1 || r.Episode != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestGenericCSVFiveStars(t *testing.T) {
	p, err := Parse("mine.csv", []byte("Title,Year,Type,Rating,Watched\nAlien,1979,movie,4,2022-01-01\nThe Wire,2002,tv,5,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != "csv" || p.Rows[0].Rating != 8 || p.Rows[1].Rating != 10 || p.Rows[1].Kind != "show" {
		t.Fatalf("%+v", p.Rows)
	}
}

func TestNotHistory(t *testing.T) {
	if _, err := Parse("x.csv", []byte("a,b\n,\n")); err == nil {
		t.Fatal("empty rows should not import")
	}
}

type fakeCat struct{ searches atomic.Int32 } // Match runs 4 workers

func (f *fakeCat) Search(_ context.Context, q string) ([]identify.Title, error) {
	f.searches.Add(1)
	switch q {
	case "Heat":
		return []identify.Title{{Kind: identify.Movie, TMDB: 949, Title: "Fuego contra fuego", OriginalTitle: "Heat", Year: 1995},
			{Kind: identify.Movie, TMDB: 1, Title: "Heat", Year: 1986}}, nil
	case "Alien":
		return []identify.Title{{Kind: identify.Movie, TMDB: 348, Title: "Alien, el octavo pasajero", OriginalTitle: "Alien", Year: 1979}}, nil
	}
	return nil, nil
}

func (f *fakeCat) Find(_ context.Context, id, source string) ([]identify.Title, error) {
	if source == "tvdb_id" && id == "81189" {
		return []identify.Title{{Kind: identify.Show, TMDB: 1396, Title: "Breaking Bad", Year: 2008}}, nil
	}
	return nil, nil
}

func TestMatch(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	cat := &fakeCat{}
	p := Parsed{Source: "letterboxd", Rows: []Row{
		{Kind: "movie", Title: "Heat", Year: 1995, Watched: true, WatchedAt: now.AddDate(-1, 0, 0)},
		{Kind: "movie", Title: "Heat", Year: 1995, Rating: 10, WatchedAt: now.AddDate(0, -1, 0)},
		{Kind: "movie", Title: "Heat", Year: 1995, Rating: 8, WatchedAt: now.AddDate(-2, 0, 0)},
		{Kind: "movie", Title: "Alien", Year: 1979, Watched: true},
		{Kind: "movie", Title: "Nope Nothing", Year: 2001, Watched: true},
	}}
	res := Match(context.Background(), cat, p, now, nil)
	if cat.searches.Load() != 3 {
		t.Errorf("each title is looked up once: %d searches", cat.searches.Load())
	}
	if len(res.Watched) != 2 || res.Watched[0].TMDB != 949 || res.Watched[1].TMDB != 348 {
		t.Fatalf("watched %+v", res.Watched)
	}
	if len(res.Ratings) != 1 || res.Ratings[0].Rating != 10 {
		t.Fatalf("the latest rating counts: %+v", res.Ratings)
	}
	if len(res.Missed) != 1 || res.Missed[0].Title != "Nope Nothing" {
		t.Fatalf("missed %+v", res.Missed)
	}
	tv := Match(context.Background(), cat, Parsed{Source: "tvtime", Rows: []Row{{Kind: "episode", TVDB: "81189", Season: 1, Episode: 2, Watched: true}}}, now, nil)
	if len(tv.Watched) != 1 || tv.Watched[0].Kind != "show" || tv.Watched[0].TMDB != 1396 || tv.Watched[0].Episode != 2 {
		t.Fatalf("%+v", tv)
	}
}
