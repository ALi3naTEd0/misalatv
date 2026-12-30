package release

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		// films
		"Heat.1995.1080p.BluRay.x264-GRP.mkv":                      "Heat (1995)",
		"Dune Part Two (2024).mkv":                                 "Dune Part Two (2024)",
		"Blade.Runner.2049.2017.2160p.UHD.BluRay.x265.mkv":         "Blade Runner 2049 (2017)",
		"Blade Runner 2049.mkv":                                    "Blade Runner 2049",
		"2001.A.Space.Odyssey.1968.1080p.mkv":                      "2001 A Space Odyssey (1968)",
		"1917.2019.1080p.WEB-DL.mkv":                               "1917 (2019)",
		"2012.mkv":                                                 "2012",
		"spider-man.2002.1080p.bluray.x264-grp.mkv":                "spider-man (2002)",
		"/m/Movies/blow-heat.1995.1080p.mkv":                       "heat (1995)",
		"/m/Movies 2024/Inception.mkv":                             "Inception",
		"/m/Heat.1995.1080p.BluRay.x264-GRP/grp-ht.mkv":            "Heat (1995)",
		"/m/Coco (2017)/Coco.mkv":                                  "Coco (2017)",
		"www.sitio.com - El.Secreto.De.Sus.Ojos.2009.1080p.mkv":    "El Secreto De Sus Ojos (2009)",
		"Coco LATINO 1080p.mkv":                                    "Coco",
		"El laberinto del fauno (2006) [1080p] [Dual].mkv":         "El laberinto del fauno (2006)",
		"(500) Days of Summer (2009).mkv":                          "(500) Days of Summer (2009)",
		"Matrix, The (1999).mkv":                                   "The Matrix (1999)",
		"Alien.1080p.mkv":                                          "Alien",
		`C:\Users\x\Videos\The.Pit.2024.2160p.WEB-DL.mkv`:          "The Pit (2024)",
		"/m/千と千尋の神隠し.2001.1080p.mkv":                               "千と千尋の神隠し (2001)",
		"They're Here 2026 2160p HMAX WEB-DL DDP5 1 H 265-GRP.mkv": "They're Here (2026)",
		// episodes
		"Severance.S02E03.Who.Is.Alive.1080p.ATVP.WEB-DL.mkv":  "Severance S02E03",
		"Dark - 1x02 - Mentiras.mkv":                           "Dark S01E02",
		"La Casa de Papel Temporada 3 Capitulo 4.avi":          "La Casa de Papel S03E04",
		"Los.Serrano.Cap.102.HDTV.mkv":                         "Los Serrano S01E02",
		"El Chavo T1E12.mp4":                                   "El Chavo S01E12",
		"/tv/Dark/Temporada 2/03 - Fantasmas.mkv":              "Dark S02E03",
		"/tv/Dark/Season 02/S02E03.mkv":                        "Dark S02E03",
		"/tv/Dark (2017)/S01E01.mkv":                           "Dark S01E01",
		"/tv/Dark S2/Episode 3.mkv":                            "Dark S02E03",
		"[SubsPlease] Sousou no Frieren - 07 (1080p) [AB].mkv": "Sousou no Frieren E07",
		"[Grp] Jujutsu Kaisen S2 - 05 [1080p].mkv":             "Jujutsu Kaisen S02E05",
		"/d/Show.Name.S01E02.720p-GRP/abc123.mkv":              "Show Name S01E02",
		"Ghosts.2021.S01E01.1080p.mkv":                         "Ghosts S01E01",
		"Carnival Row (2019) - S00E02 - Official Prologue.mkv": "Carnival Row S00E02",
		// neither
		"Some_Home_Video.mp4":     "Some Home Video",
		"VID_20261230_114522.mp4": "VID 20261230 114522",
	} {
		if got := Parse(in).Hint(); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestTriesAndRelease(t *testing.T) {
	if n := Parse("Wonder Woman 1984.mkv"); !slices.Contains(n.Tries, "Wonder Woman 1984") || n.Release {
		t.Errorf("%+v", n)
	}
	if n := Parse("Spirited Away AKA Sen to Chihiro 2001 1080p.mkv"); n.Title != "Spirited Away" || !slices.Contains(n.Tries, "Sen to Chihiro") || !n.Release {
		t.Errorf("%+v", n)
	}
	if n := Parse("Ghosts.2021.S01E01.mkv"); n.Year != 2021 || !n.Release {
		t.Errorf("%+v", n)
	}
	for f, want := range map[string]string{
		"S01E01 - Hidden Depths.mkv": "Hidden Depths",
		"Everybody.Hates.S01E02.Aaron.Rodgers.1080p.HULU.WEB-DL.AAC2.0.H.264-RAWR.mkv": "Aaron Rodgers",
		"Liar.S01E02.1080p.AMZN.WEB-DL.mkv":                                            "", "Show S01E02.mkv": "",
	} {
		if got := Parse(f).Called; got != want {
			t.Errorf("%s: called %q, want %q", f, got, want)
		}
	}
	if n := Parse("3 - The Godfather - Part III (1990).mkv"); !slices.Contains(n.Tries, "The Godfather - Part III") {
		t.Errorf("%+v", n)
	}
	if n := Parse("A Night of Knowing Nothing HHD.mkv"); !slices.Contains(n.Tries, "A Night of Knowing Nothing") {
		t.Errorf("%+v", n)
	}
	for _, f := range []string{"Vacaciones 2025.mp4", "IMG_0231.MOV", "Clase 1080p.mp4"} {
		if Parse(f).Release {
			t.Errorf("%s is no release", f)
		}
	}
	if IsVideo("song.mp3") || IsVideo("https://x.test/watch") || !IsVideo("a.MKV") {
		t.Error("video by its extension")
	}
}
