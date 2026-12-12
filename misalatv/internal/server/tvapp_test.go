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
	s.DataDir = t.TempDir()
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
	appSays := "0.1.0-beta.4"
	do := func(method, path, from, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.234:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from + ":5000"
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set(appVersionHeader, appSays)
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
	// About shows its version, kept for when it is off; only a linked app's,
	// and nothing that is no version
	ver := func() string {
		for id, st := range s.DeviceStates() {
			if st.AppLinked {
				s.mu.Lock()
				s.versions = nil // as after a restart
				s.mu.Unlock()
				return s.versionOf(id)
			}
		}
		return ""
	}
	if v := ver(); v != appSays {
		t.Fatalf("version %q", v)
	}
	appSays = "<b>9</b>"
	do("GET", "/api/v1/now", tv, tok, "")
	appSays = "9.9.9"
	do("GET", "/api/v1/now", tv, "wrong", "")
	if v := ver(); v != "0.1.0-beta.4" {
		t.Fatalf("version %q after a bad one", v)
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
// links with no code to type: MiSalaTV reads the one the app shows over
// ADB, and the app gets the proof that this MiSalaTV has it. Another box's
// still waits for you, and so does the box's next pairing, and an app
// that shows no code of its own.
func TestTVAppInstalledHereLinksWithoutCode(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkTV, rm.certFP = s.LinkTVApp, "fp"
	mux := http.NewServeMux()
	rm.routes(mux)
	s.tvAppRoutes(mux)
	h := guard(rm.gate(mux), nil)
	ask := func(from, body string, wait time.Duration) (map[string]any, string) {
		t.Helper()
		r := httptest.NewRequest("POST", "http://192.168.1.234:7791"+tvPairPath, strings.NewReader(body))
		r.RemoteAddr = from + ":5000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		p := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &p)
		id := p["id"].(string)
		st := map[string]any{}
		for end := time.Now().Add(wait); ; {
			r = httptest.NewRequest("GET", "http://192.168.1.234:7791"+tvPairPath+"/"+id, nil)
			r.RemoteAddr = from + ":5000"
			w = httptest.NewRecorder()
			h.ServeHTTP(w, r)
			st = map[string]any{}
			json.Unmarshal(w.Body.Bytes(), &st)
			if st["state"] != "waiting" || time.Now().After(end) {
				return st, id
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	const secret = "482193"
	read := func(_ context.Context, id string) string { return secret }
	rm.expectTV("192.168.1.249", read)
	if st, _ := ask("192.168.1.250", `{"name":"MIBOX4","proof":true}`, 0); st["state"] != "waiting" {
		t.Fatalf("another box got in: %v", st)
	}
	st, id := ask("192.168.1.249", `{"name":"MIBOX4","proof":true}`, 10*time.Second)
	if st["state"] != "allowed" || st["token"] == "" || st["device"] != "MIBOX4" {
		t.Fatalf("the box MiSalaTV installed on: %v", st)
	}
	if st["cert"] != "fp" || st["proof"] != pairProof(secret, id, st["token"].(string), "fp") {
		t.Fatalf("no proof the app can check: %v", st)
	}
	if st, _ := ask("192.168.1.249", `{"name":"MIBOX4","proof":true}`, 0); st["state"] != "waiting" {
		t.Fatalf("a second pairing got in without a code: %v", st)
	}
	rm.expectTV("192.168.1.249", read)
	if st, _ := ask("192.168.1.249", `{"name":"MIBOX4"}`, 0); st["state"] != "waiting" {
		t.Fatalf("an app with no code of its own got in: %v", st)
	}
}

// A device that shows its own code is allowed only with that code typed,
// and gets a proof made with it; a wrong code makes a proof the device
// rejects.
func TestTypedPairingCode(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkTV, rm.linkPhone, rm.certFP = s.LinkTVApp, s.LinkPhoneApp, "fp"
	mux := http.NewServeMux()
	rm.routes(mux)
	s.tvAppRoutes(mux)
	h := guard(rm.gate(mux), nil)
	do := func(method, path, from, body string) map[string]any {
		r := httptest.NewRequest(method, "http://192.168.1.234:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from + ":5000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		out := map[string]any{"_code": float64(w.Code)}
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	p := do("POST", tvPairPath, "192.168.1.50", `{"name":"Pixel 8","kind":"phone","install":"3f6c2a8e-1b2d-4c5e-9f00-123456789abc","proof":true}`)
	if p["code"] != nil {
		t.Fatalf("the server made up a code for a device that shows its own: %v", p)
	}
	id := p["id"].(string)
	if st := do("GET", "/api/v1/remote", "127.0.0.1", ""); !strings.Contains(fmt.Sprint(st["pending"]), "typed:true") {
		t.Fatalf("the dashboard is not told to ask for the code: %v", st["pending"])
	}
	if got := do("POST", "/api/v1/remote/pending/"+id, "127.0.0.1", `{"allow":true}`); got["_code"] != float64(http.StatusBadRequest) {
		t.Fatalf("allowed with no code: %v", got)
	}
	do("POST", "/api/v1/remote/pending/"+id, "127.0.0.1", `{"allow":true,"code":"123 456"}`)
	st := do("GET", tvPairPath+"/"+id, "192.168.1.50", "")
	if st["state"] != "allowed" || st["proof"] != pairProof("123456", id, st["token"].(string), "fp") {
		t.Fatalf("status %v", st)
	}
	if st["proof"] == pairProof("123457", id, st["token"].(string), "fp") {
		t.Fatal("a wrong code makes the same proof")
	}
	if st["proof"] == pairProof("123456", id, st["token"].(string), "other") {
		t.Fatal("another certificate makes the same proof")
	}
}
