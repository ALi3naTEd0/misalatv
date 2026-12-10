package jellyfin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func fake(t *testing.T, sessions string) *Source {
	t.Helper()
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), `Token="k1"`) {
			http.Error(w, "no", 401)
			return
		}
		asked[r.URL.Path]++
		switch r.URL.Path {
		case "/Sessions":
			w.Write([]byte(sessions))
		case "/Items":
			if r.URL.Query().Get("Ids") != "s1" || asked["/Items"] > 1 {
				t.Errorf("show asked again or wrong: %v %d", r.URL, asked["/Items"])
			}
			w.Write([]byte(`{"Items":[{"Id":"s1","ProviderIds":{"Tmdb":"1396","Tvdb":"81189","Imdb":"tt0903747"}}]}`))
		case "/System/Info":
			w.Write([]byte(`{"ServerName":"titan"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return &Source{URL: srv.URL, Key: "k1", DeviceID: 9}
}

func TestEpisodeByTheShowsIDs(t *testing.T) {
	s := fake(t, `[
	 {"UserId":"u2","NowPlayingItem":{"Id":"a","Name":"Song","Type":"Audio"},"PlayState":{}},
	 {"UserId":"u1","NowPlayingItem":{"Id":"e1","Name":"Pilot","Type":"Episode","SeriesName":"Breaking Bad","SeriesId":"s1",
	   "ParentIndexNumber":1,"IndexNumber":1,"RunTimeTicks":34800000000,"ProviderIds":{"Tmdb":"62085","Tvdb":"349232"},
	   "MediaStreams":[{"Type":"Video","Codec":"hevc","Width":3840,"Height":2160,"VideoRangeType":"DOVIWithHDR10"},
	                   {"Type":"Audio","Codec":"eac3","Profile":"Dolby Digital Plus + Dolby Atmos","Channels":6,"BitRate":768000,"IsDefault":true}]},
	  "PlayState":{"PositionTicks":6000000000,"IsPaused":false}}]`)
	ctx := context.Background()
	for range 2 { // the show's ids are asked once
		o, err := s.Poll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		id := o.Identity
		if o.State != model.StatePlaying || id == nil || id.Kind != model.KindEpisode || id.TMDB != 1396 || id.TVDB != 81189 ||
			id.Season != 1 || id.Episode != 1 || id.Title != "Breaking Bad" || id.EpisodeTitle != "Pilot" {
			t.Fatalf("%+v %+v", o, id)
		}
		if *o.Position != 10*time.Minute || *o.Duration != 58*time.Minute || o.App.ID != "jellyfin" || o.MediaID != "e1" {
			t.Fatalf("%v %v %+v", *o.Position, *o.Duration, o.App)
		}
		if v := o.Video; v.Codec != "HEVC" || v.HDR != "DV" || v.Height != 2160 || v.Audio != "Dolby Atmos" || v.AudioChannels != 6 || v.AudioKbps != 768 {
			t.Fatalf("%+v", v)
		}
	}
}

func TestMovieOnlyThisUser(t *testing.T) {
	s := fake(t, `[
	 {"UserId":"u2","NowPlayingItem":{"Id":"m2","Name":"Other","Type":"Movie","ProviderIds":{"Tmdb":"5"}},"PlayState":{}},
	 {"UserId":"u1","NowPlayingItem":{"Id":"m1","Name":"Heat","Type":"Movie","ProductionYear":1995,"ProviderIds":{"Imdb":"tt0113277","Tmdb":"949"}},
	  "PlayState":{"PositionTicks":0,"IsPaused":true}}]`)
	s.User = "u1"
	o, err := s.Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if o.State != model.StatePaused || o.Identity == nil || o.Identity.TMDB != 949 || o.Identity.IMDb != "tt0113277" || o.Hint.Title != "Heat (1995)" {
		t.Fatalf("%+v %+v", o, o.Identity)
	}
}

func TestNothingAndWrongKey(t *testing.T) {
	s := fake(t, `[{"UserId":"u1","NowPlayingItem":{"Id":"x","Name":"A song","Type":"Audio"},"PlayState":{}}]`)
	if o, err := s.Poll(context.Background()); err != nil || o.State != model.StateIdle || o.Identity != nil {
		t.Fatalf("%+v %v", o, err)
	}
	if n, err := s.Check(context.Background()); err != nil || n != "titan" {
		t.Fatal(n, err)
	}
	s.Key = "bad"
	if _, err := s.Check(context.Background()); err != ErrUnauthorized {
		t.Fatal(err)
	}
}
