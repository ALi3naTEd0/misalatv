package trakt

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Your lists are read once and shared; they are read again only when Trakt
// says they changed, and what is kept serves while Trakt asks to wait.
func TestListsAreReadOnceUntilTheyChange(t *testing.T) {
	pagePause = 0
	var asked []string
	watched, blocked := "2026-12-13T01:00:00.000Z", false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch {
		case blocked:
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
		case r.URL.Path == "/sync/last_activities":
			fmt.Fprintf(w, `{"all":"x","movies":{"watched_at":%q},"episodes":{"watched_at":"a"}}`, watched)
		case r.URL.Path == "/sync/watched/movies":
			fmt.Fprint(w, `[{"movie":{"ids":{"tmdb":603,"slug":"the-matrix-1999"}}}]`)
		default:
			fmt.Fprint(w, `[]`)
		}
	}))
	defer srv.Close()
	newTrakt := func() *Trakt {
		return &Trakt{ClientID: "id", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	}
	read := func(want string) {
		t.Helper()
		asked = nil
		seen, err := newTrakt().Seen(context.Background())
		if err != nil || !seen["movie:603"] {
			t.Fatalf("seen %v, %v", seen, err)
		}
		if got := strings.Join(asked, " "); got != want {
			t.Fatalf("asked %q, want %q", got, want)
		}
	}
	recheck := func() { newTrakt().lists().checkedAt = time.Time{} } // five minutes later
	read("/sync/last_activities /sync/watched/movies /sync/watched/shows")
	read("")
	recheck()
	read("/sync/last_activities")
	watched = "2026-12-13T02:00:00.000Z"
	recheck()
	read("/sync/last_activities /sync/watched/movies")
	blocked = true
	recheck()
	read("/sync/last_activities")
}
