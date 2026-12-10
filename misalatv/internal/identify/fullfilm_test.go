package identify

import "testing"

func TestFullFilm(t *testing.T) {
	for in, want := range map[string]string{
		"Dave Not Coming Back | FULL DOCUMENTARY":            "Dave Not Coming Back",
		"Dave Not Coming Back | FULL DOCUMENTARY | Gravitas": "Dave Not Coming Back",
		"FULL MOVIE: The Pit":                                "The Pit",
		"Free Full Movie - Night Train":                      "Night Train",
		"La Leyenda (Película completa)":                     "La Leyenda",
		"Hielo - Documental completo":                        "Hielo",
		"The Last Ride (Full Length Film)":                   "The Last Ride",
		"How I made a full movie in a week":                  "",
		"Dune full movie":                                    "", // a search phrase, not a distributor's title
		"Top 10 movies of 2026":                              "",
		"Dune: Part Two - Official Trailer":                  "",
	} {
		if got := fullFilm(in); got != want {
			t.Errorf("fullFilm(%q) = %q, want %q", in, got, want)
		}
	}
}
