package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type fakeCatalog struct{}

func (fakeCatalog) Search(ctx context.Context, q string) ([]identify.Title, error) {
	return []identify.Title{{Kind: identify.Show, TMDB: 277831, Title: "The Yogurt Shop Murders", Year: 2025}}, nil
}
func (fakeCatalog) Get(ctx context.Context, k identify.Kind, id int) (identify.Title, error) {
	if k == identify.Movie {
		return identify.Title{Kind: k, TMDB: id, Title: "A Film", Year: 2024, Runtime: 100, IMDb: "tt9"}, nil
	}
	return identify.Title{Kind: k, TMDB: id, Title: "The Yogurt Shop Murders", Year: 2025,
		Seasons: []identify.Season{{Number: 1, Episodes: 5}}}, nil
}
func (fakeCatalog) Season(ctx context.Context, show, season int) ([]identify.Episode, error) {
	var eps []identify.Episode
	for i, n := range []string{"Fire and Water", "The Fifth Victim", "Mental Evidence", "In Your Time", "The End of Wondering"} {
		eps = append(eps, identify.Episode{Number: i + 1, Name: n, Runtime: 58})
	}
	return eps, nil
}
func (fakeCatalog) Find(ctx context.Context, id, source string) ([]identify.Title, error) {
	return nil, nil
}

func rig(t *testing.T) (*API, *store.Store, *model.Session) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", now.Add(-time.Hour))
	st.SetHint(ctx, sess.ID, model.Hint{Title: "In Your Own Time", Subtitle: "The Yogurt Shop Murders"})
	st.Touch(ctx, sess.ID, now.Add(-time.Minute), 58*time.Minute, true)
	st.CloseSession(ctx, sess.ID, time.Minute, 0)
	a := &API{Store: st, Ident: &identify.Identifier{Catalog: fakeCatalog{}, Aliases: st}, Sinks: []string{"trakt"},
		Now: func() time.Time { return now }}
	return a, st, sess
}

func do(a *API, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	return rec
}

func TestIdentifyRemembersAndCounts(t *testing.T) {
	a, st, _ := rig(t)
	ctx := context.Background()
	rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4],"remember":true}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var v Session
	json.Unmarshal(rec.Body.Bytes(), &v)
	if len(v.Items) != 1 || v.Items[0].EpisodeTitle != "In Your Time" || v.Items[0].Deliveries["trakt"].Status != "pending" {
		t.Errorf("%+v", v.Items)
	}
	al, _ := st.FindAlias(ctx, store.LocalUserID, "com.wbd.stream", "The Yogurt Shop Murders", 0)
	if al == nil || al.TMDB != 277831 {
		t.Errorf("alias %+v", al)
	}
	// the season picker marks it watched
	rec = do(a, "GET", "/api/v1/shows/277831/seasons/1", "")
	var eps []Episode
	json.Unmarshal(rec.Body.Bytes(), &eps)
	if len(eps) != 5 || !eps[3].Watched || eps[0].Watched {
		t.Errorf("%+v", eps)
	}
	// insights count it, up next is E5
	rec = do(a, "GET", "/api/v1/insights?days=7", "")
	var in Insights
	json.Unmarshal(rec.Body.Bytes(), &in)
	if in.Episodes.N != 1 || in.Sessions != 1 || len(in.Services) != 1 || in.Services[0].Name != "HBO Max" || len(in.TopShows) != 1 {
		t.Errorf("%+v", in)
	}
	rec = do(a, "GET", "/api/v1/upnext", "")
	var up []UpNext
	json.Unmarshal(rec.Body.Bytes(), &up)
	if len(up) != 1 || up[0].Episode != 5 || up[0].Service.Key != "hbomax" {
		t.Errorf("up next %+v", up)
	}
	// hidden, it stays out until you watch the show again
	if rec := do(a, "POST", "/api/v1/upnext/277831/hide", `{"season":1,"episode":5}`); rec.Code != 204 {
		t.Fatalf("hide: %d %s", rec.Code, rec.Body)
	}
	rec = do(a, "GET", "/api/v1/upnext", "")
	up = nil
	json.Unmarshal(rec.Body.Bytes(), &up)
	if len(up) != 0 {
		t.Errorf("hidden still in up next: %+v", up)
	}
}

func TestWritesNeedJSON(t *testing.T) {
	a, _, _ := rig(t)
	req := httptest.NewRequest("POST", "/api/v1/sessions/1/hidden", strings.NewReader("hidden=true"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	if rec.Code != 415 {
		t.Errorf("form post: %d", rec.Code)
	}
	if rec := do(a, "POST", "/api/v1/sessions/1/hidden", `{"hidden":true}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"hidden":"ignored"`) {
		t.Errorf("hide: %d %s", rec.Code, rec.Body)
	}
}

func TestServicePrices(t *testing.T) {
	a, _, _ := rig(t)
	rec := do(a, "PUT", "/api/v1/services/hbomax", `{"price":149,"currency":"mxn","period":"month"}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var s Services
	json.Unmarshal(rec.Body.Bytes(), &s)
	if len(s.Services) != 1 || s.Services[0].Price == nil || s.Services[0].Price.Currency != "MXN" || s.Services[0].PerHour == nil {
		t.Fatalf("%+v", s)
	}
	if d := s.Services[0].Devices; len(d) != 1 || d[0] != "Box" {
		t.Errorf("devices %v", d)
	}
	if rec := do(a, "PUT", "/api/v1/settings/currency", `{"value":"usd"}`); rec.Code != 400 {
		t.Errorf("lower-case currency: %d", rec.Code)
	}
	if rec := do(a, "PUT", "/api/v1/settings/currency", `{"value":"USD"}`); rec.Code != 204 {
		t.Errorf("currency: %d", rec.Code)
	}
}

func TestServiceProfiles(t *testing.T) {
	a, _, _ := rig(t)
	a.NetflixProfile = func(context.Context) (string, error) { return "Gordo", nil }
	if rec := do(a, "PUT", "/api/v1/settings/profile:hbomax", `{"value":"  Gordo  "}`); rec.Code != 204 {
		t.Fatalf("set: %d %s", rec.Code, rec.Body)
	}
	var s Services
	json.Unmarshal(do(a, "GET", "/api/v1/services", "").Body.Bytes(), &s)
	if len(s.Services) != 1 || s.Services[0].Profile != "Gordo" || s.Services[0].ProfileFrom != "you" {
		t.Errorf("%+v", s.Services)
	}
	if rec := do(a, "PUT", "/api/v1/settings/profile:hbomax", `{"value":"`+strings.Repeat("x", 61)+`"}`); rec.Code != 400 {
		t.Errorf("long name: %d", rec.Code)
	}
}

func TestLetterboxdExport(t *testing.T) {
	a, _, _ := rig(t)
	if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"movie","tmdb":603}`); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec := do(a, "GET", "/api/v1/export/letterboxd.csv", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("%d %s", rec.Code, rec.Header())
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	// the film is 100 min and 58 were played: not finished, not exported
	if len(lines) != 1 || lines[0] != "Title,Year,imdbID,tmdbID,WatchedDate,Rewatch" {
		t.Errorf("%q", lines)
	}
	if rec := do(a, "GET", "/api/v1/export/history.csv?days=7", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "A Film") {
		t.Errorf("history: %d %s", rec.Code, rec.Body)
	}
}

func TestAddServiceByHand(t *testing.T) {
	a, _, _ := rig(t)
	rec := do(a, "POST", "/api/v1/services", `{"name":"Disney Plus"}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var s Services
	json.Unmarshal(rec.Body.Bytes(), &s)
	var disney *ServiceRow
	for i := range s.Services {
		if s.Services[i].Key == "disney" {
			disney = &s.Services[i]
		}
	}
	if disney == nil || disney.Name != "Disney+" || !disney.Added {
		t.Fatalf("%+v", s.Services)
	}
	// it stays without a price, takes one, and goes away when removed
	if rec := do(a, "PUT", "/api/v1/services/disney", `{"price":179,"currency":"MXN","period":"month"}`); rec.Code != 200 {
		t.Fatalf("price: %d", rec.Code)
	}
	json.Unmarshal(do(a, "GET", "/api/v1/services", "").Body.Bytes(), &s)
	found := false
	for _, x := range s.Services {
		if x.Key == "disney" && x.Price != nil && x.Price.Amount == 179 {
			found = true
		}
	}
	if !found {
		t.Errorf("price not kept: %+v", s.Services)
	}
	req := httptest.NewRequest("DELETE", "/api/v1/services/disney", nil)
	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	json.Unmarshal(rec.Body.Bytes(), &s)
	for _, x := range s.Services {
		if x.Key == "disney" {
			t.Errorf("still there: %+v", x)
		}
	}
	// a name MiSalaTV does not know gets its own key
	json.Unmarshal(do(a, "POST", "/api/v1/services", `{"name":"Cine Club MX"}`).Body.Bytes(), &s)
	ok := false
	for _, x := range s.Services {
		if x.Key == "cineclubmx" && x.Name == "Cine Club MX" {
			ok = true
		}
	}
	if !ok {
		t.Errorf("custom: %+v", s.Services)
	}
}

// What Plex plays has no recorded session; /now still shows it, after the
// TV's, marked live so it is not identified or hidden.
func TestNowIncludesLivePlex(t *testing.T) {
	a, _, _ := rig(t)
	rec := do(a, "GET", "/api/v1/now", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sessions":[]`) {
		t.Fatalf("nothing open, nothing live: %d %s", rec.Code, rec.Body)
	}
	a.LiveExtra = func(context.Context) []Session {
		return []Session{{App: App{ID: "plex", Name: "Plex"}, Device: Device{Name: "TV Box"}, Live: "plex", Open: true,
			Items: []Item{{Kind: "episode", Title: "Crime Scene Raw", Season: 1, Episode: 14}}}}
	}
	rec = do(a, "GET", "/api/v1/now", "")
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"live":"plex"`) || !strings.Contains(body, `"title":"Crime Scene Raw"`) {
		t.Fatalf("%d %s", rec.Code, body)
	}
}

// Correcting a session takes the wrong title's progress back out of the
// destinations; confirming the same title leaves it.
func TestCorrectionForgetsTheWrongTitlesProgress(t *testing.T) {
	a, _, _ := rig(t)
	var forgot []model.Item
	a.ForgetPlayback = func(items []model.Item) { forgot = append(forgot, items...) }
	do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"movie","tmdb":603}`)
	if len(forgot) != 0 {
		t.Fatalf("a first identification forgot %+v", forgot)
	}
	do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"movie","tmdb":603}`)
	if len(forgot) != 0 {
		t.Fatalf("the same title again forgot %+v", forgot)
	}
	if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(forgot) != 1 || forgot[0].TMDB != 603 {
		t.Errorf("forgot %+v, want the film", forgot)
	}
}

// Only the services you have on: one you disconnected leaves nothing behind.
func TestOnlyConnectedServices(t *testing.T) {
	a, _, _ := rig(t)
	a.Sinks = []string{"trakt", "simkl"}
	if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, on := range [][]string{{"trakt", "simkl"}, {"trakt"}, {}} {
		a.Sinks = on
		var v Session
		json.Unmarshal(do(a, "GET", "/api/v1/sessions/1", "").Body.Bytes(), &v)
		if len(v.Items) != 1 {
			t.Fatalf("%v: %+v", on, v)
		}
		got := v.Items[0].Deliveries
		if len(got) != len(on) {
			t.Errorf("on %v: shows %v", on, got)
		}
		for _, k := range on {
			if _, ok := got[k]; !ok {
				t.Errorf("on %v: no %s in %v", on, k, got)
			}
		}
	}
}
