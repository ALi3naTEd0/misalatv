package api

import (
	"context"
	"net/http/httptest"
	"testing"
)

// Another site's page cannot make this computer search the network; the
// dashboard can, and so can a program that sends no such header.
func TestScanNotFromAnotherSite(t *testing.T) {
	scans := 0
	a := &API{}
	a.Devices.Scan = func(context.Context) ([]FoundDevice, error) { scans++; return nil, nil }
	for site, want := range map[string]int{"cross-site": 403, "same-origin": 200, "": 200} {
		r := httptest.NewRequest("GET", "/api/v1/setup/scan", nil)
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%q: %d, want %d", site, w.Code, want)
		}
	}
	if scans != 2 {
		t.Errorf("scanned %d times, want 2", scans)
	}
}
