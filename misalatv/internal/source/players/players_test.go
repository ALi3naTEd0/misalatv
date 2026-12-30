package players

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestReadMPV(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mpv-12.json")
	os.WriteFile(file, []byte(`{"file":"/m/Heat.1995.mkv","title":"","pos":61.5,"length":10200,"paused":true,"codec":"hevc","w":3840,"h":1600,"gamma":"pq","dovi":0,"audio":"eac3","channels":6}`), 0o600)
	os.WriteFile(filepath.Join(dir, "mpv-13.json"), []byte(`{"file":`), 0o600) // half written
	ps := readMPV(dir, time.Now())
	if len(ps) != 1 {
		t.Fatalf("%+v", ps)
	}
	if p := ps[0]; p.File != "/m/Heat.1995.mkv" || !p.Paused || p.Pos != 61500*time.Millisecond || p.Video.HDR != "HDR10" || p.Video.Audio != "Dolby Digital+" {
		t.Fatalf("%+v %+v", p, p.Video)
	}
	if ps := readMPV(dir, time.Now().Add(time.Minute)); len(ps) != 0 {
		t.Fatal("one that stopped writing is closed")
	}
	readMPV(dir, time.Now().Add(2*time.Hour))
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("what a crash left is cleaned")
	}
}

func TestInstallMPV(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MPV_HOME", home)
	dir := filepath.Join(t.TempDir(), `a "b"\c`)
	if err := InstallMPV(dir); err != nil {
		t.Skip(err) // a name Windows does not allow
	}
	b, err := os.ReadFile(filepath.Join(home, "scripts", scriptName))
	if err != nil || !strings.Contains(string(b), `a \"b\"\\c"`) {
		t.Fatal(err, string(b))
	}
	if RemoveMPV() != nil || RemoveMPV() != nil {
		t.Fatal("removed, and nothing to remove")
	}
}

func TestVLCWeb(t *testing.T) {
	body := `{"state":"playing","time":754,"length":10212,"version":"3.0.21","information":{"category":{
	  "meta":{"filename":"Heat.1995.1080p.mkv","title":"GRP presents"},
	  "Emisión 0":{"Tipo":"Vídeo","Códec":"H264 - MPEG-4 AVC (part 10) (h264)","Resolución de vídeo":"1920x800","Resolución del búfer":"1920x816"},
	  "Emisión 1":{"Tipo":"Audio","Códec":"A52 Audio (aka AC3) (a52 )","Canales":"3F2R/LFE"}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, p, _ := r.BasicAuth(); p != "pw" {
			w.WriteHeader(401)
			return
		}
		if strings.HasSuffix(r.URL.Path, "playlist.json") {
			w.Write([]byte(`{"children":[{"name":"Playlist","children":[{"uri":"file:///m/a.mkv"},{"uri":"file:///m/Mis%20pelis/Heat.1995.1080p.mkv","current":"current"}]}]}`))
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	w := &Web{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "pw"}
	p, err := w.Now(context.Background())
	if err != nil || p.File != "/m/Mis pelis/Heat.1995.1080p.mkv" || p.Length != 10212*time.Second || p.Video == nil || p.Video.Height != 800 || p.Video.Codec != "H.264" {
		t.Fatalf("%+v %+v %v", p, p.Video, err)
	}
	body = `{"state":"playing","time":7,"length":200,"information":{"category":{"meta":{"filename":"song.mp3"},"Stream 0":{"Codec":"MPEG Audio layer 1/2 (mpga)"}}}}`
	if p, err := w.Now(context.Background()); err != nil || p.Video != nil {
		t.Fatalf("music has no picture: %+v %v", p, err)
	}
	body = `{"state":"stopped"}`
	if p, err := w.Now(context.Background()); p != nil || err != nil {
		t.Fatal(p, err)
	}
	w.Password = "x"
	if err := w.Check(context.Background()); !errors.Is(err, ErrPassword) {
		t.Fatal(err)
	}
	body, w.Password = `<html>`, "pw"
	if err := w.Check(context.Background()); !errors.Is(err, ErrNotVLC) {
		t.Fatal(err)
	}
}

func TestObserve(t *testing.T) {
	asked, fail := 0, false
	s := &Source{DeviceID: 4, Recognize: func(_ context.Context, p Play) (model.Hint, bool, error) {
		asked++
		if fail {
			return model.Hint{}, false, errors.New("down")
		}
		return model.Hint{Title: "Heat (1995)"}, strings.Contains(p.File, "Heat"), nil
	}}
	heat := Play{App: VLC, File: "/m/Heat.1995.mkv", Pos: time.Minute, Length: time.Hour}
	home := Play{App: MPV, File: "/m/boda.mp4", Length: time.Hour}
	song := Play{App: VLC, File: "/m/Heat.mp3", Length: time.Minute}
	live := Play{App: VLC, File: "/m/Heat.mkv"}
	ctx := context.Background()
	for range 3 {
		if o := s.observe(ctx, []Play{home, song, live}); o.State != model.StateIdle || o.App.ID != "" {
			t.Fatalf("home videos, music and what is opening say nothing: %+v", o)
		}
	}
	if asked != 1 {
		t.Fatalf("each file is looked up once: %d", asked)
	}
	paused := heat
	paused.Paused, paused.App = true, MPV
	if o := s.observe(ctx, []Play{home, paused, heat}); o.State != model.StatePlaying || o.App != VLC || *o.Position != time.Minute || o.DeviceID != 4 {
		t.Fatalf("what plays goes before what is paused: %+v", o)
	}
	if o := s.observe(ctx, []Play{paused}); o.State != model.StatePaused {
		t.Fatalf("%+v", o)
	}
	fail, asked = true, 0
	s.known = nil
	s.observe(ctx, []Play{heat})
	s.observe(ctx, []Play{heat})
	if a := s.known[heat.File+"\x00"]; asked != 1 || a.retry.IsZero() {
		t.Fatal("a failed lookup is asked again, later")
	}
}

func TestFileOf(t *testing.T) {
	for in, want := range map[string]string{
		"file:///m/El%20ni%C3%B1o%20%231.mkv": "/m/El niño #1.mkv", `C:\m\a.mkv`: `C:\m\a.mkv`,
		"http://nas/Heat.mkv?token=secret": "http://nas/Heat.mkv", "Heat.mkv": "Heat.mkv",
	} {
		if got := fileOf(in); got != want {
			t.Errorf("%s → %s", in, got)
		}
	}
}
