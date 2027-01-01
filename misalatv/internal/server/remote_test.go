package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestRemotePairing(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rm := newRemote(ctx, st, "127.0.0.1:7791")
	rm.on = true // the phone reaches it over the network
	mux := http.NewServeMux()
	rm.routes(mux)
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("page")) })
	h := rm.gate(mux)
	do := func(method, path, from, cookie, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.10:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: remoteCookie, Value: cookie})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	phone := "192.168.1.50:51000"
	if w := do("GET", "/api/v1/status", phone, "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("a phone not allowed in reached the API: %d", w.Code)
	}
	if w := do("GET", "/", phone, "", ""); w.Code != 200 {
		t.Fatalf("the page must load to show the code: %d", w.Code)
	}
	if w := do("GET", "/api/v1/status", "127.0.0.1:40000", "", ""); w.Code != 200 {
		t.Fatalf("this computer was kept out: %d", w.Code)
	}
	var ask struct{ ID, Code, State string }
	json.NewDecoder(do("POST", "/api/v1/pair", phone, "", "").Body).Decode(&ask)
	if ask.ID == "" || len(ask.Code) != 4 {
		t.Fatalf("no code: %+v", ask)
	}
	// the phone cannot let itself in, nor see who is waiting
	if w := do("POST", "/api/v1/remote/pending/"+ask.ID, phone, "", `{"allow":true}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("a phone approved itself: %d", w.Code)
	}
	if rm.Waiting() != 1 {
		t.Fatalf("waiting %d", rm.Waiting())
	}
	if w := do("POST", "/api/v1/remote/pending/"+ask.ID, "127.0.0.1:40000", "", `{"allow":true}`); w.Code != 200 {
		t.Fatalf("allow: %d %s", w.Code, w.Body)
	}
	w := do("GET", "/api/v1/pair/"+ask.ID, phone, "", "")
	var cookie string
	for _, c := range w.Result().Cookies() {
		if c.Name == remoteCookie {
			cookie = c.Value
		}
	}
	if cookie == "" || !strings.Contains(w.Body.String(), "allowed") {
		t.Fatalf("no cookie once allowed: %s", w.Body)
	}
	if w := do("GET", "/api/v1/status", phone, cookie, ""); w.Code != 200 {
		t.Fatalf("allowed phone kept out: %d", w.Code)
	}
	if w := do("GET", "/api/v1/status", "192.168.1.51:1", "made-up", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("a made-up cookie got in: %d", w.Code)
	}
	// remote access off: the phone is out at once, back in when it is on
	rm.mu.Lock()
	rm.on = false
	rm.mu.Unlock()
	if w := do("GET", "/api/v1/status", phone, cookie, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("phone still in with remote access off: %d", w.Code)
	}
	rm.mu.Lock()
	rm.on = true
	rm.mu.Unlock()
	if w := do("GET", "/api/v1/status", phone, cookie, ""); w.Code != 200 {
		t.Fatalf("phone kept out once remote access is on again: %d", w.Code)
	}
	// it is remembered across restarts, and can be taken away
	rm2 := newRemote(ctx, st, "127.0.0.1:7791")
	if len(rm2.devices) != 1 || rm2.devices[0].Name == "" {
		t.Fatalf("not saved: %+v", rm2.devices)
	}
	do("DELETE", "/api/v1/remote/devices/"+rm.devices[0].ID, "127.0.0.1:40000", "", "")
	if w := do("GET", "/api/v1/status", phone, cookie, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("forgotten phone still in: %d", w.Code)
	}
}

func TestRemoteRefused(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rm := newRemote(ctx, st, "127.0.0.1:7791")
	mux := http.NewServeMux()
	rm.routes(mux)
	h := rm.gate(mux)
	req := func(method, path, from, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	var ask struct{ ID string }
	json.NewDecoder(req("POST", "/api/v1/pair", "10.0.0.5:1", "").Body).Decode(&ask)
	req("POST", "/api/v1/remote/pending/"+ask.ID, "[::1]:2", `{"allow":false}`)
	w := req("GET", "/api/v1/pair/"+ask.ID, "10.0.0.5:1", "")
	if !strings.Contains(w.Body.String(), "refused") || len(w.Result().Cookies()) != 0 {
		t.Fatalf("refused: %s", w.Body)
	}
	for range maxPending + 1 {
		w = req("POST", "/api/v1/pair", "10.0.0.6:1", "")
	}
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("no limit on waiting devices: %d", w.Code)
	}
}

func TestDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1": "iPhone · Safari",
		"Mozilla/5.0 (Linux; Android 15; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36":                       "Android · Chrome",
		"": "Device",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%q: %q, want %q", ua, got, want)
		}
	}
}

func TestDashListenerOpens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	base := ln.Addr().String()
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hi")) })}
	wg := new(sync.WaitGroup)
	d := &dashListener{hs: hs, base: base, wg: wg, log: func(string, ...any) {}}
	d.serve(ln)
	if err := d.open(true); err != nil {
		t.Fatal(err)
	}
	if r, err := http.Get("http://" + base + "/"); err != nil || r.StatusCode != 200 {
		t.Fatalf("not reachable once open: %v", err)
	}
	if err := d.open(false); err != nil {
		t.Fatal(err)
	}
	if r, err := http.Get("http://" + base + "/"); err != nil || r.StatusCode != 200 {
		t.Fatalf("not reachable once closed again: %v", err)
	}
	hs.Close()
	wg.Wait()
}

// A request answered "no" leaves its place to the next device, even if the
// refused one never asks again.
func TestRefusedLeavesTheQueue(t *testing.T) {
	rm := &remote{pending: map[string]*PairRequest{}}
	r := httptest.NewRequest("POST", "/api/v1/pair", nil)
	r.RemoteAddr = "192.168.1.9:5000"
	for i := range maxPendingFrom {
		id := string(rune('a' + i))
		rm.pending[id] = &PairRequest{ID: id, At: time.Now(), state: "waiting", from: "192.168.1.9"}
	}
	if !rm.queueFullLocked(r) {
		t.Fatal("one address filled its share and may still ask")
	}
	rm.pending["a"].state = "refused"
	if rm.queueFullLocked(r) {
		t.Fatal("a refused request still takes a place")
	}
}
