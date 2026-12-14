package browser

import (
	"testing"
	"time"
)

func TestStreamTypes(t *testing.T) {
	video := []struct{ typ, name, hdr string }{
		{`video/mp4; codecs="avc1.640028"`, "H.264", "SDR"},
		{`video/mp4; codecs="hev1.2.6.L150.90"`, "HEVC", ""}, // 10-bit: HDR10 or not, unsaid
		{`video/mp4; codecs="hvc1.1.6.L93.90"`, "HEVC", "SDR"},
		{`video/mp4; codecs="dvh1.05.06"`, "Dolby Vision", "DV"},
		{`video/webm; codecs="vp09.02.51.10.01.09.16.09.00"`, "VP9", "HDR10"},
		{`video/webm; codecs="vp09.00.51.08.01.01.01.01.00"`, "VP9", "SDR"},
		{`video/webm; codecs="vp9"`, "VP9", "SDR"},
		{`video/mp4; codecs="av01.0.12M.10.0.110.09.18.09.0"`, "AV1", "HLG"},
		{`video/mp4; codecs="av01.0.08M.08"`, "AV1", "SDR"},
		{`video/mp4;codecs=avc1.4d401f,mp4a.40.2`, "H.264", "SDR"},
		{`video/mp4`, "", ""},
		{`text/plain; codecs="x"`, "", ""},
	}
	for _, c := range video {
		if n, h := videoCodec(c.typ); n != c.name || h != c.hdr {
			t.Errorf("%s: %q %q, want %q %q", c.typ, n, h, c.name, c.hdr)
		}
	}
	audio := map[string]string{
		`audio/mp4; codecs="ec-3"`:      "Dolby Digital+",
		`audio/mp4; codecs="mp4a.40.2"`: "AAC",
		`audio/webm; codecs="opus"`:     "Opus",
		`audio/mp4; codecs="ac-3"`:      "Dolby Digital",
		`audio/mp4`:                     "",
	}
	for typ, want := range audio {
		if got := audioCodec(typ); got != want {
			t.Errorf("%s: %q, want %q", typ, got, want)
		}
	}
}

func TestObservationWithStream(t *testing.T) {
	e := Event{State: "playing", Site: "netflix", Title: "X", Duration: 600, Position: 1,
		Width: 1280, Height: 720,
		VideoType: `video/mp4; codecs="vp09.00.31.08"`, AudioType: `audio/mp4; codecs="mp4a.40.2"`}
	o, _ := e.Observation(1, time.Now())
	if v := o.Video; v == nil || v.Codec != "VP9" || v.HDR != "SDR" || v.Audio != "AAC" || v.Width != 1280 {
		t.Fatalf("%+v", o.Video)
	}
	e.Width, e.Height, e.VideoType, e.AudioType = 0, 0, "", ""
	if o, _ := e.Observation(1, time.Now()); o.Video != nil {
		t.Fatalf("nothing known: %+v", o.Video)
	}
}

func TestViXEpisodeTitle(t *testing.T) {
	e := Event{State: "playing", Site: "vix", Title: "La Familia P. Luche, capítulo 3 temporada 2"}
	o, _ := e.Observation(1, time.Now())
	if o.Hint.Title != "La Familia P. Luche" || o.Hint.Season != 2 || o.Hint.Episode != 3 {
		t.Fatalf("%+v", o.Hint)
	}
}

func TestTaglineIsNoTitle(t *testing.T) {
	e := Event{State: "playing", Site: "primevideo", Title: "movies, TV shows, sports, and live TV"}
	if o, _ := e.Observation(1, time.Now()); o.Hint.Title != "" || o.MediaID != "" {
		t.Fatalf("%+v %q", o.Hint, o.MediaID)
	}
}

// Sites' taglines in other languages are no title either.
func TestTaglineInOtherLanguages(t *testing.T) {
	for _, s := range []string{"Regardez des films et séries", "Filme und Serien ansehen", "Assista filmes e séries",
		"Смотрите фильмы и сериалы", "Prime Video: Watch movies and TV"} {
		if !reTagline.MatchString(s) {
			t.Errorf("%q is not seen as a tagline", s)
		}
	}
	if reTagline.MatchString("Dark") {
		t.Error("a title is seen as a tagline")
	}
}

// NRK TV: the show, season and episode the extension reads from the page;
// a show numbered by dates has its date as the title and no number.
func TestNRK(t *testing.T) {
	o, ok := Event{State: "playing", Site: "nrk", MediaID: "DVFJ65100226", Title: "Bøle i Valdres 3",
		Artist: "Der ingen skulle tru at nokon kunne bu", Season: 25, Episode: 2, Position: 8, Duration: 2620}.Observation(1, time.Now())
	if !ok || o.App.ID != "web.nrk" || o.App.Name != "NRK TV" || o.Hint.Season != 25 || o.Hint.Episode != 2 ||
		o.Hint.Subtitle != "Der ingen skulle tru at nokon kunne bu" || o.MediaID != "DVFJ65100226" {
		t.Fatalf("%v %+v", ok, o)
	}
	o, _ = Event{State: "playing", Site: "nrk", Title: "4. desember", Artist: "Nytt på nytt"}.Observation(1, time.Now())
	if o.Hint.Episode != 0 || o.Hint.Title != "4. desember" {
		t.Fatalf("%+v", o.Hint)
	}
}
