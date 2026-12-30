package identify

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/release"
)

// yearCatalog also searches by year, as TMDB does.
type yearCatalog struct {
	*fakeCatalog
	byYear map[string][]Title
}

func (y yearCatalog) SearchYear(_ context.Context, _ Kind, q string, _ int) ([]Title, error) {
	return y.byYear[q], nil
}

func TestFile(t *testing.T) {
	movie := func(id int, name string, year, min int) Title {
		return Title{Kind: Movie, TMDB: id, Title: name, Year: year, Runtime: min}
	}
	show := func(id int, name string, year int) Title {
		return Title{Kind: Show, TMDB: id, Title: name, Year: year, Seasons: []Season{{0, 2}, {1, 12}, {2, 10}}}
	}
	bird, white := movie(1, "Bird", 2024, 119), movie(2, "White Bird", 2024, 120)
	white.AltNames = []string{"Bird"}
	fauno := movie(3, "Pan's Labyrinth", 2006, 118)
	fauno.OriginalTitle = "El laberinto del fauno"
	ww := movie(4, "Wonder Woman 1984", 2020, 151)
	heat95, heat86 := movie(5, "Heat", 1995, 170), movie(6, "Heat", 1986, 101)
	vera, other := show(10, "Vera", 2011), show(11, "Vera", 2024)
	eps := func(names ...string) (out []Episode) {
		for i, n := range names {
			out = append(out, Episode{Number: i + 1, Name: n, Runtime: 90})
		}
		return out
	}
	f := &fakeCatalog{titles: map[string]Title{}, searches: map[string][]Title{
		"Bird": {white}, "El laberinto del fauno": {fauno}, "Wonder Woman 1984": {ww}, "Heat": {heat95, heat86},
		"Vera": {vera, other}, "Vacaciones": {movie(9, "Vacaciones", 1999, 95)},
	}, seasons: map[string][]Episode{
		"10:1": eps("Hidden Depths", "Telling Tales"), "11:1": eps("Uno", "Dos"),
		"10:0": eps("A Special"), "10:2": eps("a", "b", "c"),
	}}
	for _, m := range []Title{bird, white, fauno, ww, heat95, heat86, vera, other, movie(9, "Vacaciones", 1999, 95)} {
		f.titles[string(m.Kind)+":"+itoa(m.TMDB)] = m
	}
	id := &Identifier{Catalog: yearCatalog{f, map[string][]Title{"Bird": {white, bird}}}}
	for _, c := range []struct {
		file            string
		minutes         float64
		tmdb, season, e int
	}{
		{"Bird.2024.HDR.2160p.WEB.H265-SLOT.mkv", 119, 1, 0, 0}, // not White Bird, "Bird" in some country
		{"El.laberinto.del.fauno.2006.1080p.mkv", 113, 3, 0, 0}, // another language, a PAL copy
		{"Wonder Woman 1984.mkv", 151, 4, 0, 0},
		{"Heat.mkv", 170, 5, 0, 0},                                     // no year: the length says which
		{"Heat.mkv", 45, 0, 0, 0},                                      // neither
		{"Heat.1995.1080p.mkv", 2, 0, 0, 0},                            // a sample
		{"Vacaciones.mp4", 12, 0, 0, 0},                                // a home video called like a film
		{"/tv/Vera/Season 1/S01E01 - Hidden Depths.mkv", 90, 10, 1, 1}, // of two shows, by the episode's name
		{"/tv/Vera/Season 1/S01E01.mkv", 90, 0, 0, 0},                  // of two shows: ask
		{"Vacaciones 1999.mp4", 70, 0, 0, 0},                           // yours, named by its year
		{"Vacaciones.1999.DVDRip.avi", 88, 9, 0, 0},                    // a film's name: another cut
		{"Vera S00E01.mkv", 90, 10, 0, 1},
		{"Vera - Episode 14.mkv", 90, 10, 2, 2}, // counted through the seasons
	} {
		it, err := id.File(context.Background(), 1, "vlc", release.Parse(c.file), time.Duration(c.minutes*float64(time.Minute)))
		if err != nil {
			t.Fatal(c.file, err)
		}
		if it == nil {
			if c.tmdb != 0 {
				t.Errorf("%s: not found, want %d", c.file, c.tmdb)
			}
			continue
		}
		if it.TMDB != c.tmdb || it.Season != c.season || it.Episode != c.e {
			t.Errorf("%s: %d S%dE%d, want %+v", c.file, it.TMDB, it.Season, it.Episode, c)
		}
	}
}
