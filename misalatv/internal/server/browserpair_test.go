package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A browser on another computer of the house links with a code you allow
// here, and then reports with its own token; it never gets into the
// dashboard, and it never takes another browser's device.
func TestBrowserFromAnotherComputer(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkBrowser, rm.browserOf = s.LinkOtherBrowser, s.browserOf
	const away = "https://cloud.example/b/0f8fad5b-d9cb-469f-a165-70867728950e"
	rm.browserRelay = func(context.Context) string { return away }
	mux := http.NewServeMux()
	rm.routes(mux)
	s.browserRoutes(mux)
	h := guard(rm.gate(mux), nil)
	const windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36"
	do := func(method, path, from, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.234:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from + ":5000"
		r.Header.Set("User-Agent", windows)
		if from != "127.0.0.1" { // the extension, from its own origin
			r.Header.Set("Origin", "chrome-extension://abcdef")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	read := func(w *httptest.ResponseRecorder) map[string]string {
		t.Helper()
		if w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		out := map[string]string{}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	const laptop = "192.168.1.50"
	pair := func(body string) (string, string) {
		t.Helper()
		p := read(do("POST", browserPairPath, laptop, "", body))
		if p["state"] != "waiting" || len(p["code"]) != 4 {
			t.Fatalf("pair %v", p)
		}
		if st := read(do("GET", browserPairPath+"/"+p["id"], laptop, "", "")); st["state"] != "waiting" || st["token"] != "" {
			t.Fatalf("before allowing %v", st)
		}
		// the laptop cannot allow itself
		if w := do("POST", "/api/v1/remote/pending/"+p["id"], laptop, "", `{"allow":true}`); w.Code < 400 {
			t.Fatalf("laptop allowed itself: %d", w.Code)
		}
		var rs RemoteState
		w := do("POST", "/api/v1/remote/pending/"+p["id"], "127.0.0.1", "", `{"allow":true}`)
		if err := json.Unmarshal(w.Body.Bytes(), &rs); err != nil || w.Code != http.StatusOK {
			t.Fatalf("allow: %d %s", w.Code, w.Body)
		}
		if len(rs.Devices) != 0 {
			t.Fatalf("a browser is not let into the dashboard: %+v", rs.Devices)
		}
		st := read(do("GET", browserPairPath+"/"+p["id"], laptop, "", ""))
		if st["state"] != "allowed" || st["token"] == "" || st["relay"] != away {
			t.Fatalf("after allowing %v", st)
		}
		if again := read(do("GET", browserPairPath+"/"+p["id"], laptop, "", "")); again["state"] != "expired" {
			t.Fatalf("the token is handed out once: %v", again)
		}
		return st["token"], st["device"]
	}

	if _, err := s.LinkBrowser(ctx, "Chrome"); err != nil { // this computer's own
		t.Fatal(err)
	}
	tok, dev := pair(`{"name":"Chrome"}`)
	if dev != "Chrome 2" { // "Chrome" is this computer's own
		t.Fatalf("device %q", dev)
	}
	ev := `{"state":"playing","site":"youtube","media_id":"v1","title":"A video","position":30,"duration":900,"browser":"Google Chrome 143","version":"0.1.19"}`
	if w := do("POST", browserEventsPath, laptop, tok, ev); w.Code != http.StatusOK {
		t.Fatalf("report from the laptop: %d %s", w.Code, w.Body)
	}
	for _, tr := range s.deviceTrackers() { // shown under its name, like a TV's model
		if tr.name == dev {
			if m := s.modelOf(tr.host); m != "Google Chrome 143" {
				t.Fatalf("model %q", m)
			}
			if v := s.DeviceStates()[tr.id].AppVersion; v != "0.1.19" {
				t.Fatalf("extension version %q", v)
			}
		}
	}
	// it still cannot open the dashboard's API
	if w := do("GET", "/api/v1/remote", laptop, tok, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("token opened the dashboard: %d", w.Code)
	}
	// a second laptop with the same browser gets its own device
	if _, dev2 := pair(`{"name":"Chrome"}`); dev2 != "Chrome 3" {
		t.Fatalf("second laptop %q", dev2)
	}
	// a name alone does not take a linked browser's place
	if _, dev3 := pair(`{"name":"Chrome","again":"` + dev + `"}`); dev3 != "Chrome 4" {
		t.Fatalf("took %s with its name only: %q", dev, dev3)
	}
	// asking again as the device it was, with its token, keeps it
	if _, dev3 := pair(`{"name":"Chrome","again":"` + dev + `","token":"` + tok + `"}`); dev3 != dev {
		t.Fatalf("again %q", dev3)
	}
	// but never as another browser's device
	if _, dev4 := pair(`{"name":"Chrome","again":"Firefox","token":"` + tok + `"}`); dev4 != "Chrome 5" {
		t.Fatalf("took another device: %q", dev4)
	}
	if id, _ := s.browserDevice(ctx, tok); id != 0 {
		t.Fatal("the old token of a browser linked again still works")
	}
	// removing a browser unlinks it: its token stops working
	tok5, dev5 := pair(`{"name":"Chrome"}`)
	var id int64
	var host5, host2 string
	for _, tr := range s.deviceTrackers() {
		if tr.name == dev5 {
			id, host5 = tr.id, tr.host
		}
		if tr.name == dev {
			host2 = tr.host
		}
	}
	if w := do("POST", browserEventsPath, laptop, tok5, ev); w.Code != http.StatusOK || s.modelOf(host5) == "" {
		t.Fatalf("report: %d, model %q", w.Code, s.modelOf(host5))
	}
	if err := s.RemoveBrowser(ctx, id); err != nil {
		t.Fatal(err)
	}
	if id, _ := s.browserDevice(ctx, tok5); id != 0 {
		t.Fatal("a removed browser still reports")
	}
	// its model goes with it; another browser's stays
	if m := s.modelOf(host5); m != "" {
		t.Fatalf("a removed browser's model stays: %q", m)
	}
	if m := s.modelOf(host2); m != "Google Chrome 143" {
		t.Fatalf("another browser's model went: %q", m)
	}
	for _, d := range s.Config.Devices {
		if d.Name == dev5 {
			t.Fatal("a removed browser is still in the settings")
		}
	}
}
