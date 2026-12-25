package prime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Amazon rotates session-token on its answers and treats an old one used
// again as a stolen session. Whatever it answered (a refusal too), what it
// renewed or deleted reaches the saved session, so a restart goes on with
// the current tokens.
func TestTokensSavedOnARefusalToo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session-token", Value: "new", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "csm-old", Value: "", Path: "/", MaxAge: -1})
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	path := savedSession(t)
	s, _ := LoadSaved(path)
	s.Cookies["session-token"], s.Cookies["csm-old"] = "old", "z"
	s.Save(path)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := c.History(context.Background()); !errors.Is(err, ErrRefused) {
		t.Fatalf("err %v", err)
	}
	s, _ = LoadSaved(path)
	if s.Cookies["session-token"] != "new" {
		t.Errorf("rotated token not saved on a 503: %q", s.Cookies["session-token"])
	}
	if _, ok := s.Cookies["csm-old"]; ok {
		t.Error("deleted cookie kept")
	}
	if time.Since(s.LastRead) > time.Minute {
		t.Error("last read not kept")
	}
}

// Connecting again saves a new session while the client runs: the next
// request uses it, not the tokens the client started with.
func TestJarFollowsTheSavedSession(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-main-av"); err == nil {
			got = c.Value
		}
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	path := savedSession(t)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	c.History(context.Background())
	if got != "x" {
		t.Fatalf("first request sent %q", got)
	}
	time.Sleep(5 * time.Millisecond)
	(&Saved{Cookies: map[string]string{"at-main-av": "fresh"}, SavedAt: time.Now()}).Save(path)
	c.History(context.Background())
	if got != "fresh" {
		t.Errorf("after connecting again sent %q", got)
	}
}

// A restart right after a read does not read again: the pause is in the
// saved session, not only in memory.
func TestPaceOutlivesARestart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	path := savedSession(t)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := c.HistoryPaced(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := restarted.HistoryPaced(context.Background()); !errors.Is(err, ErrTooSoon) {
		t.Errorf("after a restart: %v, want ErrTooSoon", err)
	}
}

// Connecting checks the session by reading the history, and Amazon rotates
// the token in that answer: the session kept has the new one, and counts the
// check as the last read.
func TestConnectKeepsTheTokenOfItsCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session-token", Value: "after-check", Path: "/"})
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	browser := map[string]string{"at-main-av": "x", "session-token": "before-check"}
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return browser, nil }}
	if _, err := c.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := newSaved(c.current(browser), c, nil, false, time.Now())
	if s.Cookies["session-token"] != "after-check" || s.Cookies["at-main-av"] != "x" {
		t.Errorf("kept %v", s.Cookies)
	}
	if s.LastRead.IsZero() {
		t.Error("the check is not counted as a read")
	}
	if browser["session-token"] != "before-check" {
		t.Error("changed the browser's map")
	}
}

// MiSalaTV stopping while Amazon answers must not lose the token it
// renewed: the request goes on to its end, the token is saved, and Wait
// returns only then.
func TestAStopDoesNotCutARequestOff(t *testing.T) {
	answering := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(answering)
		time.Sleep(300 * time.Millisecond)
		http.SetCookie(w, &http.Cookie{Name: "session-token", Value: "new", Path: "/"})
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	path := savedSession(t)
	s, _ := LoadSaved(path)
	s.Cookies["session-token"] = "old"
	s.Save(path)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	ctx, stop := context.WithCancel(context.Background())
	go func() { <-answering; stop() }()
	go c.History(ctx)
	<-answering
	time.Sleep(20 * time.Millisecond)
	c.Wait()
	if s, _ = LoadSaved(path); s.Cookies["session-token"] != "new" {
		t.Errorf("a stop lost the renewed token: %q", s.Cookies["session-token"])
	}
}

// A sign-out is kept with the session, for the next run.
func TestSignedOutIsKept(t *testing.T) {
	path := savedSession(t)
	at := time.Now()
	SetSignedOut(path, at)
	if s, _ := LoadSaved(path); !s.SignedOutAt.Equal(at.Round(0)) && s.SignedOutAt.Sub(at).Abs() > time.Millisecond {
		t.Errorf("%v", s.SignedOutAt)
	}
}

// The window counts as signed in on any Prime Video page but Amazon's
// sign-in and its checks.
func TestSignedInPage(t *testing.T) {
	for u, want := range map[string]bool{
		"https://www.primevideo.com/settings/watch-history":              true,
		"https://www.primevideo.com/region/na/storefront":                true,
		"https://www.primevideo.com/ap/signin?openid.return_to=x":        false,
		"https://www.amazon.com/ap/signin":                               false,
		"https://www.primevideo.com/auth/return/ref=av_auth_ap?_t=x":     false,
		"https://www.primevideo.com/region/na/ap/mfa?arb=x":              false,
		"https://evil.example/primevideo.com/settings/watch-history":     false,
		"https://www.primevideo.com.evil.example/settings/watch-history": false,
	} {
		if got := signedInPage(u); got != want {
			t.Errorf("%s: %v", u, got)
		}
	}
}

// Amazon's quoted cookies go out as a browser sends them, quotes and all,
// and come back from the saved session the same way.
func TestQuotedCookiesKeepTheirQuotes(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Cookie")
		w.Header().Add("Set-Cookie", `session-token="new+token/="; Path=/`)
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	path := savedSession(t)
	s, _ := LoadSaved(path)
	s.Cookies["x-main-av"] = `"a@b"`
	s.Save(path)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := c.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `x-main-av="a@b"`) {
		t.Errorf("sent %s", got)
	}
	s, _ = LoadSaved(path)
	if s.Cookies["session-token"] != `"new+token/="` || s.Cookies["x-main-av"] != `"a@b"` {
		t.Errorf("saved %v", s.Cookies)
	}
	restarted := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := restarted.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `session-token="new+token/="`) {
		t.Errorf("after a restart sent %s", got)
	}
}

// The window's session carries the cookies of the Amazon site that renews
// it, and only the sites it is signed in to.
func TestWindowSessionCoversAmazonsSite(t *testing.T) {
	for d, want := range map[string]string{
		"primevideo.com": "primevideo.com", "www.primevideo.com": "primevideo.com",
		"amazon.com.mx": "amazon.com.mx", "www.amazon.com.mx": "amazon.com.mx",
		"evilprimevideo.com": "", "notamazon.com": "", "example.com": "",
	} {
		if got := cookieGroup(d); got != want {
			t.Errorf("cookieGroup(%q) = %q, want %q", d, got, want)
		}
	}
	if !siteSignedIn(map[string]string{"at-acbmx": "x"}) || siteSignedIn(map[string]string{"session-id": "x"}) {
		t.Error("siteSignedIn")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil },
		Sites: map[string]map[string]string{"amazon.com.mx": {"at-acbmx": "y", "x-acbmx": `"z"`}}}
	if _, err := c.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.siteCookies()["amazon.com.mx"]; got["at-acbmx"] != "y" || got["x-acbmx"] != `"z"` {
		t.Errorf("kept %v", got)
	}
}

// What a connect read is matched at once, with no second request.
func TestConnectHandsItsReadOver(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	}))
	defer srv.Close()
	path := savedSession(t)
	window := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path)}
	if _, err := window.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, _ := LoadSaved(path)
	s.LastRead = time.Now()
	s.Save(path)
	handOver(path, window)
	loop := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if !loop.NextRead().IsZero() {
		t.Error("the loop would wait")
	}
	// the dashboard looking first neither asks Amazon nor uses it up
	if _, err := loop.HistoryPaced(context.Background()); !errors.Is(err, ErrTooSoon) {
		t.Errorf("the dashboard's check: %v", err)
	}
	if v, ok := loop.ConnectRead(); !ok || len(v) == 0 || asked != 1 {
		t.Fatalf("%d entries, %d requests, %v", len(v), asked, ok)
	}
	if _, ok := loop.ConnectRead(); ok {
		t.Error("handed over twice")
	}
}

// Connect goes straight to the window with a session Amazon ended, and the
// first read after a sign-in keeps its distance from the last request.
func TestConnectPacing(t *testing.T) {
	now := time.Now()
	for name, c := range map[string]struct {
		old  *Saved
		want bool
	}{
		"never connected": {nil, true},
		"working":         {&Saved{LastRead: now}, true},
		"refusing":        {&Saved{WaitUntil: now.Add(time.Minute)}, false},
		"signed out":      {&Saved{SignedOutAt: now.Add(-time.Hour)}, false},
	} {
		if got := askFirst(c.old, now); got != c.want {
			t.Errorf("%s: asks first %v, want %v", name, got, c.want)
		}
	}
	was := lastRequest.Load()
	defer lastRequest.Store(was)
	lastRequest.Store(now.Add(-12 * time.Second).UnixMilli())
	if d := untilNextRead(nil, now); d < MinGap-13*time.Second || d > MinGap-11*time.Second {
		t.Errorf("12 s after a request: wait %v", d)
	}
	lastRequest.Store(0)
	if d := untilNextRead(&Saved{LastRead: now.Add(-time.Hour)}, now); d != 0 {
		t.Errorf("an hour after: wait %v", d)
	}
	if d := untilNextRead(&Saved{LastRead: now.Add(-30 * time.Second)}, now); d != MinGap-30*time.Second {
		t.Errorf("30 s after the saved read: wait %v", d)
	}
}
