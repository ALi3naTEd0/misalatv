package roku

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

type fakeRoku struct {
	power, app, player string
	limited            bool
}

func (f *fakeRoku) server(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/query/device-info":
			w.Write([]byte(`<?xml version="1.0"?><device-info><serial-number>X004</serial-number><power-mode>` + f.power + `</power-mode></device-info>`))
		case "/query/active-app":
			w.Write([]byte(`<?xml version="1.0"?><active-app>` + f.app + `</active-app>`))
		case "/query/media-player":
			if f.limited {
				http.Error(w, "ECP command not allowed in Limited mode.", http.StatusForbidden)
				return
			}
			w.Write([]byte(`<?xml version="1.0"?>` + f.player))
		default:
			http.NotFound(w, r)
		}
	}))
}

func observe(t *testing.T, f *fakeRoku) (model.Observation, *Source) {
	srv := f.server(t)
	t.Cleanup(srv.Close)
	s := &Source{Host: strings.TrimPrefix(srv.URL, "http://"), DeviceID: 7}
	o, err := s.observe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return o, s
}

func TestPlayingNetflix(t *testing.T) {
	o, s := observe(t, &fakeRoku{power: "PowerOn",
		app: `<app id="12" type="appl" version="5.2">Netflix</app>`,
		player: `<player error="false" state="play"><plugin id="12" name="Netflix"/>
			<format audio="eac3" captions="none" container="mp4" drm="widevine" video="hevc_b" video_res="3840x2160"/>
			<position>754321 ms</position><duration>2700000 ms</duration><is_live>false</is_live></player>`})
	if o.State != model.StatePlaying || o.App.ID != "netflix" || o.App.Name != "Netflix" {
		t.Fatalf("%+v", o)
	}
	if o.Position == nil || *o.Position != 754321*time.Millisecond || o.Duration == nil || *o.Duration != 45*time.Minute {
		t.Fatalf("position %v duration %v", o.Position, o.Duration)
	}
	if v := o.Video; v == nil || v.Codec != "HEVC" || v.Width != 3840 || v.Height != 2160 || v.Audio != "Dolby Digital+" {
		t.Fatalf("video %+v", o.Video)
	}
	if s.ID != "X004" {
		t.Fatalf("serial %q", s.ID)
	}
}

func TestPausedUnknownChannel(t *testing.T) {
	o, _ := observe(t, &fakeRoku{power: "PowerOn",
		app:    `<app id="703635" type="appl">ViX</app>`,
		player: `<player state="pause"><plugin id="703635" name="ViX"/><position>1000 ms</position><is_live>false</is_live></player>`})
	if o.State != model.StatePaused || o.App.ID != "roku.vix" || o.Duration != nil {
		t.Fatalf("%+v", o)
	}
}

func TestHomeOffAndLimited(t *testing.T) {
	if o, _ := observe(t, &fakeRoku{power: "PowerOn", app: `<app>Roku</app>`}); o.State != model.StateIdle || o.App.ID != "" {
		t.Fatalf("home: %+v", o)
	}
	home := &fakeRoku{power: "PowerOn", app: `<app id="562859" type="home" ui-location="home">Roku Dynamic Menu</app>`,
		player: `<player state="buffer"><plugin id="native-ui" name="Native UI"/><duration>15018 ms</duration></player>`}
	if o, _ := observe(t, home); o.State != model.StateIdle || o.App.ID != "" {
		t.Fatalf("home screen preview counted: %+v", o)
	}
	if o, _ := observe(t, &fakeRoku{power: "DisplayOff", app: `<app id="12">Netflix</app>`}); o.State != model.StateOff {
		t.Fatalf("display off: %+v", o)
	}
	if o, _ := observe(t, &fakeRoku{power: "PowerOn", app: `<app id="12">Netflix</app>`, player: `<player state="none"/>`}); o.State != model.StateIdle || o.App.ID != "netflix" {
		t.Fatalf("app open, nothing playing: %+v", o)
	}
	if o, _ := observe(t, &fakeRoku{power: "PowerOn", app: `<app id="12">Netflix</app>`, limited: true}); o.State != model.StatePlaying || o.Position != nil {
		t.Fatalf("limited: %+v", o)
	}
}

func TestRunReportsOff(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	s := &Source{Host: "127.0.0.1:1", Poll: 10 * time.Millisecond, Retry: 50 * time.Millisecond}
	var got []model.Observation
	s.Run(ctx, func(o model.Observation) { got = append(got, o) })
	if len(got) != 1 || got[0].State != model.StateOff {
		t.Fatalf("one off, not repeated: %+v", got)
	}
}
