package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// MiSalaTV's app on a TV links with a code you allow here, then hands over
// what it kept with its own token, in order; it never gets into the
// dashboard.
func TestTVAppLinksAndHandsOver(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkTV = s.LinkTVApp
	rm.tvReads = s.tvReads
	mux0 := http.NewServeMux()
	mux0.HandleFunc("GET /api/v1/now", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"sessions":[]}`)) })
	mux0.HandleFunc("GET /api/v1/history", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	mux := mux0
	rm.routes(mux)
	s.tvAppRoutes(mux)
	h := guard(rm.gate(mux), nil)
	do := func(method, path, from, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.234:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from + ":5000"
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	read := func(w *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		if w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		out := map[string]any{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	const tv = "192.168.1.249"
	p := read(do("POST", tvPairPath, tv, "", `{"name":"MIBOX4"}`))
	if p["state"] != "waiting" || len(p["code"].(string)) != 4 {
		t.Fatalf("pair %v", p)
	}
	if w := do("POST", "/api/v1/remote/pending/"+p["id"].(string), tv, "", `{"allow":true}`); w.Code < 400 {
		t.Fatalf("the TV allowed itself: %d", w.Code)
	}
	if w := do("POST", "/api/v1/remote/pending/"+p["id"].(string), "127.0.0.1", "", `{"allow":true}`); w.Code != http.StatusOK {
		t.Fatalf("allow: %d %s", w.Code, w.Body)
	}
	st := read(do("GET", tvPairPath+"/"+p["id"].(string), tv, "", ""))
	tok, _ := st["token"].(string)
	if st["state"] != "allowed" || tok == "" || st["device"] != "MIBOX4" {
		t.Fatalf("after allowing %v", st)
	}
	if !s.tvAppLinked("MIBOX4") {
		t.Fatal("not linked")
	}
	// what it kept while this computer was off, then now
	start := time.Now().Add(-3 * time.Minute)
	var snaps []string
	for i := 0; i < 3; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		snaps = append(snaps, fmt.Sprintf(`{"at":%d,"awake":true,"uptime_ms":%d,"sessions":[{"package":"com.google.android.youtube.tv","state":3,"position":%d,"speed":1,"updated":%d,"actions":382,"title":"Big Buck Bunny"}]}`,
			at.UnixMilli(), 100000+i*60000, i*60000, 100000+i*60000))
	}
	body := `{"snapshots":[` + strings.Join(snaps, ",") + `]}`
	if got := read(do("POST", tvReportPath, tv, tok, body)); got["taken"] != float64(3) || got["device"] != "MIBOX4" {
		t.Fatalf("report %v", got)
	}
	if w := do("POST", tvReportPath, tv, "wrong", body); w.Code != http.StatusUnauthorized {
		t.Fatalf("a wrong token reported: %d", w.Code)
	}
	// it reads what its screen shows, and nothing else
	if w := do("GET", "/api/v1/now", tv, tok, ""); w.Code != http.StatusOK {
		t.Fatalf("the TV app cannot read what plays: %d", w.Code)
	}
	if w := do("GET", "/api/v1/now", tv, "wrong", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("a wrong token read what plays: %d", w.Code)
	}
	if w := do("GET", "/api/v1/history", tv, tok, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("the TV app read the history: %d", w.Code)
	}
	if w := do("GET", "/api/v1/remote", tv, tok, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("the TV app read the approvals: %d", w.Code)
	}
	// the session starts when the TV saw it, not when it got here
	deadline := time.Now().Add(5 * time.Second)
	for {
		var started int64
		err := s.Store.DB().QueryRowContext(ctx, `SELECT started_at FROM sessions WHERE app_id='com.google.android.youtube.tv' ORDER BY id DESC LIMIT 1`).Scan(&started)
		if err == nil {
			if d := time.UnixMilli(started).Sub(start); d < -time.Second || d > time.Second {
				t.Fatalf("session started %v, the TV saw it %v", time.UnixMilli(started), start)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no session: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The app MiSalaTV installed on a box itself (over ADB, which trusts it)
// links with no code; another box's still waits for one, and the box's
// next pairing too.
func TestTVAppInstalledHereLinksWithoutCode(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkTV = s.LinkTVApp
	mux := http.NewServeMux()
	rm.routes(mux)
	s.tvAppRoutes(mux)
	h := guard(rm.gate(mux), nil)
	ask := func(from string) map[string]any {
		t.Helper()
		r := httptest.NewRequest("POST", "http://192.168.1.234:7791"+tvPairPath, strings.NewReader(`{"name":"MIBOX4"}`))
		r.RemoteAddr = from + ":5000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		p := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &p)
		r = httptest.NewRequest("GET", "http://192.168.1.234:7791"+tvPairPath+"/"+p["id"].(string), nil)
		r.RemoteAddr = from + ":5000"
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		st := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &st)
		return st
	}
	rm.expectTV("192.168.1.249")
	if st := ask("192.168.1.250"); st["state"] != "waiting" {
		t.Fatalf("another box got in: %v", st)
	}
	st := ask("192.168.1.249")
	if st["state"] != "allowed" || st["token"] == "" || st["device"] != "MIBOX4" {
		t.Fatalf("the box MiSalaTV installed on: %v", st)
	}
	if st := ask("192.168.1.249"); st["state"] != "waiting" {
		t.Fatalf("a second pairing got in without a code: %v", st)
	}
}
