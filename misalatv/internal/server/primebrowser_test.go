package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The browser is told to read Prime's history only while a viewing waits
// for its title, less and less often, and never without its token.
func TestPrimeByBrowser(t *testing.T) {
	s, dir := setupServer(t)
	s.DataDir = dir
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	mux := http.NewServeMux()
	s.browserRoutes(mux)
	s.primeBrowserRoutes(mux)
	h := guard(mux, nil)
	do := func(method, token, body string) (int, string) {
		r := httptest.NewRequest(method, "http://127.0.0.1:7791"+browserPrimePath, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("Origin", "chrome-extension://abcdef")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	tok, err := s.LinkBrowser(ctx, "Firefox")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"GET", "POST"} {
		if c, _ := do(m, "nope", `{}`); c != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", m, c)
		}
	}
	if _, b := do("GET", tok, ""); b != `{"read":false}` {
		t.Errorf("nothing waits: %s", b)
	}
	dev, _ := s.Store.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	sess, err := s.Store.StartSession(ctx, dev, model.App{ID: "com.amazon.amazonvideo.livingroom", Name: "Prime Video"}, "", time.Now().Add(-20*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	s.Store.Touch(ctx, sess.ID, time.Now(), 20*time.Minute, true)
	if _, b := do("GET", tok, ""); b != `{"read":true}` {
		t.Errorf("a viewing waits: %s", b)
	}
	if _, b := do("GET", tok, ""); b != `{"read":false}` {
		t.Errorf("asked again at once: %s", b)
	}
	if st := s.PrimeStatus(ctx); st.Browser != "Firefox" || st.Error != "" {
		t.Errorf("status %+v", st)
	}
	// Amazon asks to sign in: said, and left alone for a while
	if c, b := do("POST", tok, `{"error":"closed"}`); c != http.StatusOK {
		t.Errorf("closed: %d %s", c, b)
	}
	if st := s.PrimeStatus(ctx); !strings.Contains(st.Error, "sign in") {
		t.Errorf("status after closed %+v", st)
	}
	now := time.Now()
	if s.primeByBrowser(ctx, now.Add(50*time.Minute)) || !s.primeByBrowser(ctx, now.Add(61*time.Minute)) {
		t.Error("the wait after it did not open is an hour")
	}
	// a history that does not list it: no error, nothing identified
	if c, b := do("POST", tok, `{"profile":"Ann","entries":[{"id":"m1","title":"Old","kind":"movie","time":1000}]}`); c != http.StatusOK || b != `{"identified":0}` {
		t.Errorf("history: %d %s", c, b)
	}
	if st := s.PrimeStatus(ctx); st.Error != "" || st.Reading != "Ann" {
		t.Errorf("status after a read %+v", st)
	}
}

// The reads for one viewing end; another viewing starts them again.
func TestPrimeBrowserPacing(t *testing.T) {
	var b primeBrowser
	now, n := time.Now(), 0
	for i := range 7 * 24 * 60 {
		if b.due(1, now.Add(time.Duration(i)*time.Minute)) {
			n++
		}
	}
	if n != len(primeBrowserWaits)+1 {
		t.Errorf("%d reads in a week for one viewing", n)
	}
	if !b.due(2, now.AddDate(0, 0, 8)) {
		t.Error("another viewing is read")
	}
}
