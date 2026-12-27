package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// MiSalaTV's app on a phone links with a code you allow here, as a device
// of its own known by its install ID; it sends a title to a linked TV,
// which gets it with its next report; it hands over a Prime Video session;
// it cannot do what only the dashboard does, and a TV cannot do what only
// a phone does.
func TestPhoneAppLinksSendsToTheTVAndConnects(t *testing.T) {
	s, _ := setupServer(t)
	s.DataDir = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.on = true // the phone reaches it over the network
	rm.linkTV, rm.linkPhone, rm.tvReads = s.LinkTVApp, s.LinkPhoneApp, s.tvReads
	s.remote = rm
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/upnext", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`[]`)) })
	rm.routes(mux)
	s.tvAppRoutes(mux)
	s.phoneAppRoutes(mux)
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
	link := func(from, body string) (string, string) {
		t.Helper()
		p := read(do("POST", tvPairPath, from, "", body))
		if w := do("POST", "/api/v1/remote/pending/"+p["id"].(string), "127.0.0.1", "", `{"allow":true}`); w.Code != http.StatusOK {
			t.Fatalf("allow: %d %s", w.Code, w.Body)
		}
		st := read(do("GET", tvPairPath+"/"+p["id"].(string), from, "", ""))
		return st["token"].(string), st["device"].(string)
	}
	const phoneIP, tvIP = "192.168.1.50", "192.168.1.249"
	install := "3f6c2a8e-1b2d-4c5e-9f00-123456789abc"
	// waiting phones show up in the alerts of a linked phone (later)
	phone, dev := link(phoneIP, `{"name":"Pixel 8","kind":"phone","install":"`+install+`"}`)
	if dev != "Pixel 8" || s.deviceKind("Pixel 8") != "phoneapp" {
		t.Fatalf("phone linked as %q (%s)", dev, s.deviceKind(dev))
	}
	// linked again from another address: the same device
	phone, dev = link("192.168.1.77", `{"name":"Pixel 8","kind":"phone","install":"`+install+`"}`)
	if dev != "Pixel 8" {
		t.Fatalf("linked again as %q", dev)
	}
	n := 0
	for _, d := range s.Config.Devices {
		if d.Kind == "phoneapp" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d phone devices", n)
	}
	if got := read(do("GET", appTVsPath, phoneIP, phone, "")); len(got["tvs"].([]any)) != 0 {
		t.Fatalf("tvs before one is linked: %v", got)
	}
	tv, tvDev := link(tvIP, `{"name":"MIBOX4"}`)
	if got := read(do("GET", appTVsPath, phoneIP, phone, "")); len(got["tvs"].([]any)) != 1 || got["tvs"].([]any)[0] != tvDev {
		t.Fatalf("tvs %v", got)
	}
	// a title to the TV: it comes with the TV's next report, once
	if w := do("POST", appOpenPath, phoneIP, phone, `{"link":"javascript:alert(1)"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("a non-https link was taken: %d", w.Code)
	}
	if got := read(do("POST", appOpenPath, phoneIP, phone, `{"link":"https://www.netflix.com/title/80057281","app":"com.netflix.ninja","service":"netflix","title":"Stranger Things"}`)); got["tv"] != tvDev {
		t.Fatalf("open %v", got)
	}
	rep := read(do("POST", tvReportPath, tvIP, tv, `{"snapshots":[{"awake":true,"uptime_ms":1,"sessions":[]}]}`))
	open, _ := rep["open"].([]any)
	if len(open) != 1 || open[0].(map[string]any)["link"] != "https://www.netflix.com/title/80057281" {
		t.Fatalf("the TV got %v", rep)
	}
	if rep = read(do("POST", tvReportPath, tvIP, tv, `{"snapshots":[{"awake":true,"uptime_ms":2,"sessions":[]}]}`)); rep["open"] != nil {
		t.Fatalf("opened twice: %v", rep)
	}
	// Prime Video: a signed-in session is kept for the identify loop
	if w := do("POST", appPrimePath, phoneIP, phone, `{"cookies":{"session-id":"1"}}`); w.Code != http.StatusBadRequest {
		t.Fatalf("a signed-out Prime session was kept: %d", w.Code)
	}
	read(do("POST", appPrimePath, phoneIP, phone, `{"cookies":{"session-id":"1","at-main-av":"x"}}`))
	// a test never asks Amazon: the session is told to wait
	prime.SetWait(prime.SessionPath(s.DataDir), time.Now().Add(time.Hour), 1)
	if saved, err := prime.LoadSaved(prime.SessionPath(s.DataDir)); err != nil || saved.Cookies["at-main-av"] != "x" {
		t.Fatalf("prime session %v %v", saved, err)
	}
	if fi, err := os.Stat(prime.SessionPath(s.DataDir)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("prime session file %v %v", fi, err)
	}
	st := read(do("GET", appStatusPath, phoneIP, phone, ""))
	if p := st["prime"].(map[string]any); p["connected"] != true {
		t.Fatalf("services %v", st)
	}
	if n := st["netflix"].(map[string]any); n["connected"] != false {
		t.Fatalf("netflix connected with no session: %v", st)
	}
	if w := do("POST", appNetflixPath, phoneIP, phone, `{"cookies":{"other":"1"}}`); w.Code != http.StatusBadRequest {
		t.Fatalf("a Netflix session without NetflixId was taken: %d", w.Code)
	}
	// alerts: a device waiting to come in
	do("POST", tvPairPath, "192.168.1.90", "", `{"name":"Living room"}`)
	if got := read(do("GET", appAlertsPath, phoneIP, phone, "")); len(got["asks"].([]any)) != 1 {
		t.Fatalf("alerts %v", got)
	}
	// what only a phone does is not for a TV, nor what only the dashboard does for a phone
	if w := do("POST", appOpenPath, tvIP, tv, `{"link":"https://x"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("a TV sent a title: %d", w.Code)
	}
	if w := do("GET", "/api/v1/remote", phoneIP, phone, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("the phone read the approvals: %d", w.Code)
	}
	if w := do("GET", "/api/v1/upnext", phoneIP, phone, ""); w.Code != http.StatusOK {
		t.Fatalf("the phone cannot read Up next: %d", w.Code)
	}
	// away from home (the relay's way for the widget): its key, made from
	// the token, reads Up next and nothing else; the token itself does not
	// come in that way, nor the key any other, nor a TV's
	rm.phoneRelay = func(context.Context) string { return "https://x/p/1" }
	if got := read(do("GET", appAlertsPath, phoneIP, phone, "")); got["relay"] != "https://x/p/1" {
		t.Fatalf("the phone is not told its way in from away: %v", got)
	}
	away := func(path, key string) int {
		r := httptest.NewRequest("GET", "http://127.0.0.1"+path, nil)
		r.RemoteAddr = relayPhone
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		s.awayGate(mux).ServeHTTP(w, r) // the relay's requests do not go through the gate
		return w.Code
	}
	key := awayKey(hashToken(phone))
	for _, c := range []struct {
		what string
		got  int
		want int
	}{
		{"its key", away("/api/v1/upnext", key), 200},
		{"the approvals", away("/api/v1/remote", key), 401},
		{"the alerts", away(appAlertsPath, key), 401},
		{"the token", away("/api/v1/upnext", phone), 401},
		{"no key", away("/api/v1/upnext", ""), 401},
		{"a TV's key", away("/api/v1/upnext", awayKey(hashToken(tv))), 401},
		{"the key at home", do("GET", "/api/v1/upnext", phoneIP, key, "").Code, 401},
	} {
		if c.got != c.want {
			t.Fatalf("away with %s: %d, want %d", c.what, c.got, c.want)
		}
	}
	// the dashboard inside the app: the phone's token gets it a cookie,
	// one per phone (asked again, the old one stops working); a TV's
	// token gets none
	if w := do("POST", appDashPath, tvIP, tv, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("a TV got into the dashboard: %d", w.Code)
	}
	withCookie := func(c string) int {
		r := httptest.NewRequest("GET", "http://192.168.1.234:7791/api/v1/remote", nil)
		r.RemoteAddr = phoneIP + ":5000"
		r.AddCookie(&http.Cookie{Name: remoteCookie, Value: c})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	first := read(do("POST", appDashPath, phoneIP, phone, ""))
	if first["cookie"] != remoteCookie || withCookie(first["value"].(string)) != http.StatusOK {
		t.Fatalf("the app's cookie does not open the dashboard: %v", first)
	}
	second := read(do("POST", appDashPath, phoneIP, phone, ""))
	if withCookie(first["value"].(string)) != http.StatusUnauthorized || withCookie(second["value"].(string)) != http.StatusOK {
		t.Fatal("asked again: the old cookie should stop and the new one work")
	}
	apps := 0
	for _, d := range rm.devices {
		if d.App == dev {
			apps++
		}
	}
	if apps != 1 {
		t.Fatalf("%d ways in for one phone", apps)
	}
	// removed in Remote access: the cookie and the app's token both stop,
	// so the phone cannot mint itself a new cookie
	rm.forgetApp = func(ctx context.Context, d string) { _ = s.unlinkApp(ctx, d) }
	var id string
	for _, d := range rm.devices {
		if d.App == dev {
			id = d.ID
		}
	}
	read(do("DELETE", "/api/v1/remote/devices/"+id, "127.0.0.1", "", ""))
	if withCookie(second["value"].(string)) != http.StatusUnauthorized {
		t.Fatal("the removed phone's cookie still works")
	}
	if w := do("POST", appDashPath, phoneIP, phone, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("the removed phone minted a new cookie: %d", w.Code)
	}
	if c := away("/api/v1/upnext", key); c != http.StatusUnauthorized {
		t.Fatalf("the removed phone still reads from away: %d", c)
	}
	if w := do("GET", "/api/v1/upnext", tvIP, tv, ""); w.Code != http.StatusOK {
		t.Fatalf("removing the phone cut the TV too: %d", w.Code)
	}
}
