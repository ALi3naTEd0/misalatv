package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }), []string{"misalatv.home.lan"})
	do := func(method, host string, hdr map[string]string) int {
		r := httptest.NewRequest(method, "http://"+host+"/api/v1/watchlist", strings.NewReader("{}"))
		r.Host = host
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, c := range []struct {
		method, host string
		hdr          map[string]string
		want         int
	}{
		{"GET", "127.0.0.1:7791", nil, 204},
		{"GET", "localhost:7791", nil, 204},
		{"GET", "[::1]:7791", nil, 204},
		{"GET", "100.64.0.3:8444", nil, 204},
		{"GET", "titan.tail1234.ts.net", nil, 204},
		{"GET", "misalatv.home.lan", nil, 204},
		{"POST", "127.0.0.1:7791", nil, 204}, // curl, scripts
		{"POST", "127.0.0.1:7791", map[string]string{"Sec-Fetch-Site": "same-origin"}, 204},
		// DNS rebinding: someone else's name pointed at this computer
		{"GET", "evil.example:7791", nil, http.StatusMisdirectedRequest},
		{"GET", "127.0.0.1.evil.example", nil, http.StatusMisdirectedRequest},
		// another site's page posting here
		{"POST", "127.0.0.1:7791", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"POST", "127.0.0.1:7791", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
	} {
		if got := do(c.method, c.host, c.hdr); got != c.want {
			t.Errorf("%s %s %v: %d, want %d", c.method, c.host, c.hdr, got, c.want)
		}
	}
}
