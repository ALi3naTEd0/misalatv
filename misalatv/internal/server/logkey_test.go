package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The key in the log lets one device in, once, from the network only.
func TestLogKey(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rm := newRemote(ctx, st, "0.0.0.0:7791")
	mux := http.NewServeMux()
	rm.routes(mux)
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	h := rm.gate(mux)
	do := func(method, path, from, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.10:7791"+path, strings.NewReader(body))
		r.RemoteAddr = from
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	type asked struct {
		ID  string
		Key bool
	}
	ask := func(from string) (a asked) {
		json.NewDecoder(do("POST", "/api/v1/pair", from, "").Body).Decode(&a)
		return
	}
	try := func(a asked, from, key string) int {
		return do("POST", "/api/v1/pair/"+a.ID+"/key", from, fmt.Sprintf(`{"key":%q}`, key)).Code
	}
	if a := ask("192.168.1.40:1"); a.Key || try(a, "192.168.1.40:1", "") != http.StatusForbidden {
		t.Fatal("let in with no key made")
	}
	key := rm.newLogKey()
	if len(key) != 9 || key[4] != '-' {
		t.Fatalf("key %q", key)
	}
	// through the relay it is worth nothing
	if a := ask("relay"); a.ID == "" || a.Key || try(a, "relay", key) != http.StatusForbidden {
		t.Fatal("the relay may use the key")
	}
	const phone = "192.168.1.50:51000"
	a := ask(phone)
	if !a.Key {
		t.Fatal("the page is not told there is a key")
	}
	if c := try(a, phone, "WRONG-KEY"); c != http.StatusForbidden {
		t.Fatalf("wrong key: %d", c)
	}
	if do("GET", "/api/v1/status", phone, "").Code != http.StatusUnauthorized {
		t.Fatal("in after a wrong key")
	}
	if c := try(a, phone, strings.ToLower(strings.Replace(key, "-", " ", 1))); c != 200 { // as people type it
		t.Fatalf("right key: %d", c)
	}
	w := do("GET", "/api/v1/pair/"+a.ID, phone, "")
	if len(w.Result().Cookies()) != 1 || do("GET", "/api/v1/status", phone, "", w.Result().Cookies()[0]).Code != 200 {
		t.Fatalf("not in with the key: %s", w.Body)
	}
	// once
	b := ask("192.168.1.51:1")
	if b.Key || try(b, "192.168.1.51:1", key) != http.StatusForbidden {
		t.Fatal("the key worked twice")
	}
	// guessing stops, even for the right one
	key = rm.newLogKey()
	for range logKeyTries {
		try(b, "192.168.1.51:1", "AAAA-AAAA")
	}
	if c := try(b, "192.168.1.51:1", key); c != http.StatusTooManyRequests {
		t.Fatalf("after many wrong keys: %d", c)
	}
}
