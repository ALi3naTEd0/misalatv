package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The recovery code neither goes out nor comes in through misala.tv.
func TestRecoveryCodeOnlyAtHome(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Server{Store: st, DataDir: t.TempDir()}
	mux := http.NewServeMux()
	s.copyRoutes(mux, &cloud.Copies{Link: &cloud.Link{Settings: storeSettings{st}, DataDir: s.DataDir}}, "7791")
	ask := func(from, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"code":""}`))
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	for _, from := range []string{"relay", "relay-browser", "relay-phone"} {
		for _, p := range []string{"/api/v1/cloud/copy/code", "/api/v1/cloud/copies/a/restore"} {
			if w := ask(from, p); w.Code != http.StatusForbidden {
				t.Errorf("%s from %s: %d", p, from, w.Code)
			}
		}
	}
	for from, want := range map[string]bool{"relay": true, "127.0.0.1:5000": false} {
		r := httptest.NewRequest("GET", "/api/v1/cloud/copy", nil)
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if got := strings.Contains(w.Body.String(), `"home":"http://127.0.0.1:7791"`); got != want {
			t.Errorf("state from %s: %s", from, w.Body)
		}
	}
	w := ask("127.0.0.1:5000", "/api/v1/cloud/copy/code")
	if b, _ := io.ReadAll(w.Body); w.Code != http.StatusOK || !strings.Contains(string(b), `"code":"`) {
		t.Fatalf("at home: %d %s", w.Code, b)
	}
}
