package kodi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func fake(t *testing.T, item string, speed int) *Source {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "kodi" || p != "pw" {
			http.Error(w, "no", 401)
			return
		}
		var req struct{ Method string }
		json.NewDecoder(r.Body).Decode(&req)
		res := map[string]string{
			"Player.GetActivePlayers":       `[{"playerid":1,"type":"video"}]`,
			"Player.GetProperties":          `{"time":{"hours":0,"minutes":12,"seconds":5},"totaltime":{"hours":1,"minutes":50,"seconds":0},"speed":` + string(rune('0'+speed)) + `}`,
			"Player.GetItem":                `{"item":` + item + `}`,
			"VideoLibrary.GetTVShowDetails": `{"tvshowdetails":{"uniqueid":{"tmdb":"1396","tvdb":"81189"},"imdbnumber":"tt0903747"}}`,
			"Application.GetProperties":     `{"name":"Kodi","version":{"major":21,"minor":3}}`,
		}[req.Method]
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":` + res + `}`))
	}))
	t.Cleanup(srv.Close)
	return &Source{Host: srv.URL, User: "kodi", Password: "pw", DeviceID: 3}
}

func TestLibraryEpisode(t *testing.T) {
	s := fake(t, `{"id":7,"type":"episode","title":"Pilot","showtitle":"Breaking Bad","tvshowid":2,"season":1,"episode":1,"file":"/m/bb/s01e01.mkv",
	  "streamdetails":{"video":[{"codec":"hevc","width":3840,"height":2160,"hdrtype":"dolbyvision"}],"audio":[{"codec":"eac3","channels":6}]}}`, 1)
	var seen model.Identity
	s.Seen = func(_ string, id model.Identity) { seen = id }
	o, err := s.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if o.State != model.StatePlaying || *o.Position != 12*time.Minute+5*time.Second || *o.Duration != 110*time.Minute || o.MediaID != "/m/bb/s01e01.mkv" {
		t.Fatalf("%+v", o)
	}
	if seen.TMDB != 1396 || seen.Kind != model.KindEpisode || seen.Season != 1 || seen.Episode != 1 || o.Hint.Subtitle != "Breaking Bad" {
		t.Fatalf("%+v %+v", seen, o.Hint)
	}
	if v := o.Video; v.Codec != "HEVC" || v.HDR != "DV" || v.Audio != "Dolby Digital+" {
		t.Fatalf("%+v", v)
	}
	if n, err := s.Check(context.Background()); err != nil || n != "Kodi 21.3" {
		t.Fatal(n, err)
	}
}

func TestLooseFilePaused(t *testing.T) {
	s := fake(t, `{"type":"unknown","label":"Heat.1995.1080p.BluRay.x264.mkv","file":"/m/Heat.1995.1080p.BluRay.x264.mkv"}`, 0)
	seen := false
	s.Seen = func(string, model.Identity) { seen = true }
	o, err := s.Poll(context.Background())
	if err != nil || o.State != model.StatePaused || o.Hint.Title != "Heat (1995)" || seen {
		t.Fatalf("%+v %v", o, err)
	}
	s.Password = "bad"
	if _, err := s.Poll(context.Background()); err != ErrUnauthorized {
		t.Fatal(err)
	}
}

func TestFileTitle(t *testing.T) {
	for in, want := range map[string]string{
		"The.Pit.2024.2160p.WEB-DL.mkv": "The Pit (2024)",
		"Dune Part Two (2024).mkv":      "Dune Part Two (2024)",
		"Some_Home_Video.mp4":           "Some Home Video",
		"Alien.1080p.mkv":               "Alien",
		"/m/Bad.Times.At.The.El.Royale.2018.1080p.BluRay.x264-BLOW/blow-bad.times.at.the.el.royale.2018.1080p.bluray.x264.mkv": "Bad Times At The El Royale (2018)",
		"/m/Movies/blow-heat.1995.1080p.mkv": "heat (1995)",
	} {
		if got := fileTitle("", in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
