package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

type fakeRater struct {
	mu    sync.Mutex
	sent  []int
	had   []sink.Rated
	calls chan struct{}
}

func (f *fakeRater) Name() string { return "trakt" }
func (f *fakeRater) Ratings(context.Context) ([]sink.Rated, error) {
	return f.had, nil
}
func (f *fakeRater) Rate(_ context.Context, kind string, tmdb, rating int) error {
	f.mu.Lock()
	f.sent = append(f.sent, rating)
	f.mu.Unlock()
	f.calls <- struct{}{}
	return nil
}

func TestRatingsStayUnlessTurnedOn(t *testing.T) {
	a, _, _ := rig(t)
	fr := &fakeRater{calls: make(chan struct{}, 4), had: []sink.Rated{{Kind: "movie", TMDB: 7, Rating: 6, Title: "On Trakt"}}}
	a.Raters = func() []sink.Rater { return []sink.Rater{fr} }

	if rec := do(a, "PUT", "/api/v1/ratings/movie/603", `{"rating":9,"title":"The Matrix","year":1999}`); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	select {
	case <-fr.calls:
		t.Fatal("a rating went to Trakt without being turned on")
	case <-time.After(50 * time.Millisecond):
	}
	var got Ratings
	json.Unmarshal(do(a, "GET", "/api/v1/ratings", "").Body.Bytes(), &got)
	if got.Ratings["movie:603"].Rating != 9 || got.Ratings["movie:7"].Source != "trakt" || len(got.Send) != 0 || len(got.CanSend) != 1 {
		t.Fatalf("%+v", got)
	}
	if rec := do(a, "PUT", "/api/v1/settings/rate:trakt", `{"value":"1"}`); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	do(a, "DELETE", "/api/v1/ratings/movie/603", "")
	select {
	case <-fr.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("turned on, the removal should reach Trakt")
	}
	if fr.sent[0] != 0 {
		t.Fatalf("%v", fr.sent)
	}
	if rec := do(a, "PUT", "/api/v1/ratings/movie/603", `{"rating":11}`); rec.Code != 400 {
		t.Fatalf("a rating is 1 to 10: %d", rec.Code)
	}
}

func TestImportFlow(t *testing.T) {
	a, st, _ := rig(t)
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("file", "mine.csv")
	fw.Write([]byte("title,year,type,season,episode,rating\nThe Yogurt Shop Murders,2025,tv,1,2,9\n"))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/import", &b)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	if rec.Code != 202 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var s ImportState
	for i := 0; i < 100; i++ {
		json.Unmarshal(do(a, "GET", "/api/v1/import", "").Body.Bytes(), &s)
		if s.Job != nil && s.Job.State != "matching" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s.Job == nil || s.Job.State != "done" || s.Job.Watched != 1 || len(s.Imports) != 1 || s.Imports[0].Episodes != 1 {
		t.Fatalf("%+v %+v", s.Job, s.Imports)
	}
	rs, _ := st.Ratings(context.Background(), 1)
	if len(rs) != 0 {
		t.Fatalf("an episode's rating is not the show's: %+v", rs)
	}
	if rec := do(a, "DELETE", "/api/v1/import/csv", ""); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	ws, _ := st.AllWatched(context.Background(), 1)
	if len(ws) != 0 {
		t.Fatalf("%+v", ws)
	}
}
