package server

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
)

// A session with no entry of its own is the title before it only when its
// bookmark moved meanwhile (2026-12-31: a new title was taken for the last).
func TestNetflixPlayedAgain(t *testing.T) {
	start := time.Now().Add(-8 * time.Minute)
	for name, c := range map[string]struct {
		bookmark time.Time
		played   time.Duration
		want     int
	}{
		"stopped two minutes before": {start.Add(-2 * time.Minute), 7 * time.Minute, 0},
		"stopped seconds before":     {start.Add(-6 * time.Second), 7 * time.Minute, 0},
		"plays again":                {start.Add(7 * time.Minute), 7 * time.Minute, 1},
		"played again for a moment":  {start.Add(time.Minute), time.Minute, 1},
		"Netflix gives no bookmark":  {time.UnixMilli(0), 7 * time.Minute, 1},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/settings/viewed/" {
				io.WriteString(w, `<script>netflix.reactContext = {"models":{"userInfo":{"data":{"name":"Me","authURL":"a","userGuid":"GUID1"}},"serverDefs":{"data":{"BUILD_IDENTIFIER":"v1"}}}}</script>`)
				return
			}
			fmt.Fprintf(w, `{"video":{"id":10,"type":"show","title":"High Korea","seasons":[{"seq":1,"episodes":[{"id":11,"seq":1,"bookmark":{"watchedDate":%d,"offset":668}}]}]}}`, c.bookmark.UnixMilli())
		}))
		s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		cl := &netflix.Client{BaseURL: srv.URL, Cookies: func() (map[string]string, string, error) {
			return map[string]string{"NetflixId": "abc"}, "test", nil
		}}
		got := s.netflixPlayed(t.Context(), cl, []netflix.Pair{{
			Session: &model.Session{ID: 1, StartedAt: start, LastPlayAt: start.Add(c.played)},
			Viewed:  netflix.Viewed{MovieID: 11, Series: 10, Title: "High Korea"}}})
		srv.Close()
		if len(got) != c.want {
			t.Errorf("%s: %d kept, want %d", name, len(got), c.want)
		}
	}
}
