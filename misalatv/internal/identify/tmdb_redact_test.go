package identify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A network error must not quote the key from the request's URL.
func TestNetworkErrorHidesTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer srv.Close()
	c := &TMDB{Key: "secret-key-123", BaseURL: srv.URL, HTTP: &http.Client{Timeout: 20 * time.Millisecond}}
	var out any
	err := c.get(context.Background(), "/search/multi", nil, &out)
	if err == nil {
		t.Fatal("no error")
	}
	if strings.Contains(err.Error(), "secret-key-123") || strings.Contains(err.Error(), "api_key") {
		t.Errorf("key in the error: %v", err)
	}
}
