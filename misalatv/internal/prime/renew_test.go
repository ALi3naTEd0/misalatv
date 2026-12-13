package prime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// The read after Amazon's sign-in page goes out with the tokens that answer
// renewed, and gets the history (2026-12-10, 16:28 and 16:30).
func TestReadAfterTheSignInPageUsesTheRenewedTokens(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/settings/watch-history", func(w http.ResponseWriter, r *http.Request) {
		if k, err := r.Cookie("session-token"); err == nil && k.Value == "renewed" {
			w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session-token", Value: "renewed", Path: "/"})
		http.Redirect(w, r, "/ap/signin", http.StatusFound)
	})
	mux.HandleFunc("/ap/signin", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<form></form>")) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	path := savedSession(t)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := c.History(context.Background()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("first read: %v", err)
	}
	if v, err := c.History(context.Background()); err != nil || len(v) == 0 {
		t.Errorf("second read: %d, %v", len(v), err)
	}
}

// The log line says what the sign-in page asks for, never a value.
func TestSignInAsksHasNoValues(t *testing.T) {
	u, _ := url.Parse("https://www.amazon.com.mx/ap/signin?openid.pape.max_auth_age=0&openid.return_to=https%3A%2F%2Fx%2F%3Ftoken%3DSECRET")
	got := signInAsks(u, []byte(`<input type="hidden" name="appActionToken" value="SECRET"/><input name="email" value="me@example.com"><input name="email">`))
	if got != "max_auth_age=0 appActionToken email" {
		t.Errorf("%q", got)
	}
}
