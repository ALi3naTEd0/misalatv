package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBrowserExtension(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	mux := http.NewServeMux()
	s.browserRoutes(mux)
	h := guard(mux, nil)
	do := func(path, origin, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:7791"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:5000"
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	// another site cannot link a browser
	if w := do("/api/v1/browser/link", "https://evil.example", "", `{"name":"Chrome"}`); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site link: %d", w.Code)
	}
	tok, err := s.LinkBrowser(ctx, "Chrome")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Config.Devices) != 1 || s.Config.Devices[0].Kind != "browser" {
		t.Fatalf("devices %+v", s.Config.Devices)
	}
	ev := `{"state":"playing","site":"youtube","media_id":"v1","title":"A video","artist":"A channel","position":30,"duration":900}`
	if w := do(browserEventsPath, "chrome-extension://abcdef", "nope", ev); w.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", w.Code)
	}
	// The new browser's source may not be listening yet (slow on Windows),
	// so the report is sent again, as the extension does every few seconds.
	tr := s.deviceTrackers()[0].tr
	deadline := time.Now().Add(10 * time.Second)
	for i := 0; ; i++ {
		if i%20 == 0 {
			if w := do(browserEventsPath, "chrome-extension://abcdef", tok, ev); w.Code != http.StatusOK {
				t.Fatalf("report: %d %s", w.Code, w.Body)
			}
		}
		if o, _ := tr.Last(); o.App.ID == "web.youtube" && o.Hint.Title == "A video" {
			break
		}
		if time.Now().After(deadline) {
			o, _ := tr.Last()
			t.Fatalf("never reached the tracker: %+v", o)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// linking again keeps the device and replaces the token
	tok2, err := s.LinkBrowser(ctx, "chrome")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Config.Devices) != 1 || len(s.deviceTrackers()) != 1 {
		t.Fatalf("relinking added a device: %+v", s.Config.Devices)
	}
	if w := do(browserEventsPath, "chrome-extension://abcdef", tok, ev); w.Code != http.StatusUnauthorized {
		t.Fatalf("old token still works: %d", w.Code)
	}
	if w := do(browserEventsPath, "", tok2, ev); w.Code != http.StatusOK {
		t.Fatalf("new token: %d", w.Code)
	}
}
