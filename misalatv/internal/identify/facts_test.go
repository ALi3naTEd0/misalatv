package identify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestFacts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		more := r.URL.Query().Get("append_to_response")
		switch {
		case r.URL.Path == "/movie/5" && more == "credits,release_dates":
			w.Write([]byte(`{"id":5,"title":"The Trial","original_title":"El juicio","release_date":"2020-01-02","runtime":95,"original_language":"es",
				"overview":"All of it","genres":[{"name":"Documentary"}],"vote_average":7.5,"vote_count":3,"production_countries":[{"iso_3166_1":"MX"}],
				"credits":{"cast":[{"name":"Ana","character":"Self","profile_path":"/a.jpg"},{"name":"Luis","character":"Self - Lawyer"},{"name":"Eva","character":"Selfish Woman"}],
				"crew":[{"name":"D","job":"Director"},{"name":"P","job":"Producer"},{"name":"W","job":"Writer"},{"name":"W","job":"Screenplay"}]},
				"release_dates":{"results":[{"iso_3166_1":"US","release_dates":[{"certification":""},{"certification":"R"}]}]}}`))
		case r.URL.Path == "/tv/7" && more == "aggregate_credits,content_ratings":
			w.Write([]byte(`{"id":7,"name":"X","original_name":"X","first_air_date":"2021-02-03","status":"Ended","origin_country":["US"],
				"vote_average":8.1,"vote_count":300,"networks":[{"name":"HBO"}],"created_by":[{"name":"C"}],
				"seasons":[{"season_number":0,"episode_count":4},{"season_number":1,"episode_count":8},{"season_number":2,"episode_count":6}],
				"aggregate_credits":{"cast":[{"name":"Ana","roles":[{"character":"Rue"}]}],
				"crew":[{"name":"One","jobs":[{"job":"Director","episode_count":1}]},{"name":"Most","jobs":[{"job":"Director","episode_count":9}]}]},
				"content_ratings":{"results":[{"iso_3166_1":"US","rating":"TV-MA"},{"iso_3166_1":"MX","rating":"18"}]}}`))
		default:
			t.Errorf("asked for %s", r.URL)
		}
	}))
	defer srv.Close()
	c := &TMDB{BaseURL: srv.URL, Language: "en"}
	f, err := c.Facts(context.Background(), Movie, 5, "MX")
	want := Facts{Overview: "All of it", Directors: []string{"D"}, Writers: []string{"W"}, Genres: []string{"Documentary"}, Countries: []string{"MX"},
		Language: "es", Original: "El juicio", Rated: "R", Released: "2020-01-02", Runtime: 95,
		Cast: []Person{{Name: "Ana", Photo: photoBase + "/a.jpg"}, {Name: "Luis", Role: "Lawyer"}, {Name: "Eva", Role: "Selfish Woman"}}}
	if err != nil || !reflect.DeepEqual(f, want) {
		t.Errorf("film: %v\n got %+v\nwant %+v", err, f, want)
	}
	f, err = c.Facts(context.Background(), Show, 7, "MX")
	want = Facts{Directors: []string{"Most", "One"}, Creators: []string{"C"}, Countries: []string{"US"}, Rated: "18", Networks: []string{"HBO"},
		Released: "2021-02-03", Seasons: 2, Episodes: 14, Ended: true, Rating: 8.1, Cast: []Person{{Name: "Ana", Role: "Rue"}}}
	if err != nil || !reflect.DeepEqual(f, want) {
		t.Errorf("show: %v\n got %+v\nwant %+v", err, f, want)
	}
}
