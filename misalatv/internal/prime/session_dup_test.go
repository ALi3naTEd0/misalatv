package prime

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Amazon can renew a token on the site's domain and, in the same answer,
// delete the same name on the host alone. The browser keeps the renewed
// one; the saved session must too, or the first read after a restart goes
// without it and Amazon signs the session out.
func TestRenewalNotLostToADeleteOnAnotherDomain(t *testing.T) {
	token := "x"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := false
		for _, c := range r.Cookies() {
			if c.Name == "session-token" && c.Value == token {
				ok = true
			}
		}
		if !ok {
			http.Redirect(w, r, "/ap/signin", http.StatusFound)
			return
		}
		if r.URL.Path == "/settings/watch-history" {
			token = "y"
			http.SetCookie(w, &http.Cookie{Name: "session-token", Value: token, Path: "/", Domain: "primevideo.com"})
			http.SetCookie(w, &http.Cookie{Name: "session-token", Value: "", Path: "/", MaxAge: -1}) // the host's own copy
			w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
		}
	}))
	defer srv.Close()
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}}
	path := savedSession(t)
	s, _ := LoadSaved(path)
	s.Cookies["session-token"] = "x"
	s.Save(path)
	mk := func() *Client {
		return &Client{BaseURL: "http://www.primevideo.com", Cookies: SessionCookies(path), SessionPath: path, HTTP: &http.Client{Transport: tr}}
	}
	if _, err := mk().History(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s, _ := LoadSaved(path); s.Cookies["session-token"] != "y" {
		t.Fatalf("saved token %q, want the renewed one", s.Cookies["session-token"])
	}
	if _, err := mk().History(context.Background()); err != nil {
		t.Fatalf("after a restart: %v", err)
	}
}
