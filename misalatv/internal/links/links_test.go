package links

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type mem map[string]string

func (m mem) Setting(_ context.Context, _ int64, k, def string) (string, error) {
	if v, ok := m[k]; ok {
		return v, nil
	}
	return def, nil
}
func (m mem) SetSetting(_ context.Context, _ int64, k, v string) error { m[k] = v; return nil }

func TestLinks(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_ = r.ParseForm()
		q := r.Form.Get("query")
		if !strings.Contains(q, `"66732"`) || !strings.Contains(q, "P4983") || !strings.Contains(r.UserAgent(), "MiSalaTV/test") {
			t.Errorf("query %s, agent %s", q, r.UserAgent())
		}
		w.Write([]byte(`{"results":{"bindings":[
 {"kind":{"value":"show"},"tmdb":{"value":"66732"},"p":{"value":"http://www.wikidata.org/prop/direct/P1874"},"v":{"value":"80057281"}},
 {"kind":{"value":"show"},"tmdb":{"value":"1399"},"p":{"value":"http://www.wikidata.org/prop/direct/P8298"},"v":{"value":"series/urn:hbo:series:GVU2cggagzYNJjhsJATwo"}},
 {"kind":{"value":"show"},"tmdb":{"value":"100088"},"p":{"value":"http://www.wikidata.org/prop/direct/P8298"},"v":{"value":"show/93ba22b1-833e-47ba-ae94-8ee7b9eefa9a"}},
 {"kind":{"value":"show"},"tmdb":{"value":"100088"},"p":{"value":"http://www.wikidata.org/prop/direct/P7760"},"v":{"value":"999"}},
 {"kind":{"value":"show"},"tmdb":{"value":"33765"},"p":{"value":"http://www.wikidata.org/prop/direct/P7761"},"v":{"value":"300014190"}}
]}}`))
	}))
	defer srv.Close()
	f := &Finder{Store: mem{}, Endpoint: srv.URL, Version: "test"}
	refs := []Ref{{"show", 66732}, {"show", 1399}, {"show", 100088}, {"show", 33765}, {"show", 5}}
	got := f.Links(context.Background(), refs)
	want := map[Ref]map[string]string{
		{"show", 66732}:  {"netflix": "https://www.netflix.com/title/80057281"},
		{"show", 100088}: {"hbomax": "https://play.max.com/show/93ba22b1-833e-47ba-ae94-8ee7b9eefa9a"}, // a movie ID on a show is left out
		{"show", 33765}:  {"tubi": "https://tubitv.com/series/300014190"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for r, m := range want {
		for k, v := range m {
			if got[r][k] != v || len(got[r]) != len(m) {
				t.Fatalf("%v: got %v, want %v", r, got[r], m)
			}
		}
	}
	// a month without asking again, also for titles Wikidata does not know
	f.Links(context.Background(), refs)
	if asked.Load() != 1 {
		t.Fatalf("asked %d times", asked.Load())
	}
}

func TestLinksWikidataDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "busy", 503) }))
	defer srv.Close()
	m := mem{}
	f := &Finder{Store: m, Endpoint: srv.URL}
	if got := f.Links(context.Background(), []Ref{{"movie", 1}}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	if len(m) != 0 {
		t.Fatal("a failed ask was kept: it would not be asked again for a month")
	}
}

// Down, it is not asked again at once: every page would wait for it.
func TestLinksRestAfterAFailure(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Error(w, "busy", 503)
	}))
	defer srv.Close()
	f := &Finder{Store: mem{}, Endpoint: srv.URL}
	f.Links(context.Background(), []Ref{{"movie", 1}})
	f.Links(context.Background(), []Ref{{"movie", 2}})
	if n := asked.Load(); n != 1 {
		t.Fatalf("asked %d times", n)
	}
	f.restTo = f.restTo.Add(-rest)
	f.Links(context.Background(), []Ref{{"movie", 2}})
	if n := asked.Load(); n != 2 {
		t.Fatalf("after the rest: asked %d times", n)
	}
}
