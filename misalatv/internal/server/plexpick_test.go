package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A Plex server is used only when its identity is one of the account's.
func TestPickPlexServerChecksIdentity(t *testing.T) {
	serve := func(id string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + id + `"}}`))
		}))
	}
	other, mine := serve("someone-else"), serve("abc")
	defer other.Close()
	defer mine.Close()
	ctx := context.Background()
	// a server answering with another identity is passed over
	u, err := pickPlexServer(ctx, []plexServer{{id: "abc", uris: map[bool][]string{true: {other.URL, mine.URL}}}})
	if err != nil || u != mine.URL {
		t.Fatalf("picked %q, %v", u, err)
	}
	if _, err := pickPlexServer(ctx, []plexServer{{id: "abc", uris: map[bool][]string{true: {other.URL}}}}); err == nil {
		t.Fatal("used a server that is not the account's")
	}
}
