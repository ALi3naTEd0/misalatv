package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fast(p *Provider, c *Code) { c.interval, slowStep = 10*time.Millisecond, 10*time.Millisecond }

func TestTraktDeviceFlow(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("trakt-api-key") != "ID" {
			t.Errorf("no api key on %s", r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/oauth/device/code":
			json.NewEncoder(w).Encode(map[string]any{"device_code": "DEV", "user_code": "ABCD1234",
				"verification_url": "https://trakt.tv/activate", "expires_in": 600, "interval": 5})
		case "/oauth/device/token":
			if body["code"] != "DEV" || body["client_id"] != "ID" || body["client_secret"] != "" {
				t.Errorf("token body %v", body)
			}
			if polls.Add(1) < 3 {
				w.WriteHeader(400) // waiting for the user
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "AT", "refresh_token": "RT", "expires_in": 7776000, "created_at": 1000})
		case "/users/settings":
			if r.Header.Get("Authorization") != "Bearer AT" {
				w.WriteHeader(401)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"user": map[string]string{"username": "edfortuny"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	p := &Provider{Service: "trakt", ClientID: "ID", BaseURL: srv.URL} // a new app: no secret
	c, err := p.Start(context.Background())
	if err != nil || c.UserCode != "ABCD1234" || c.URL != "https://trakt.tv/activate" {
		t.Fatalf("%+v %v", c, err)
	}
	fast(p, c)
	tok, err := p.Wait(context.Background(), c)
	if err != nil || tok.AccessToken != "AT" || tok.RefreshToken != "RT" || tok.ExpiresAt != 1000+7776000 || tok.Account != "edfortuny" || tok.ClientID != "ID" {
		t.Fatalf("%+v %v", tok, err)
	}
}

func TestTraktDenied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/device/code" {
			json.NewEncoder(w).Encode(map[string]any{"device_code": "DEV", "user_code": "X", "expires_in": 600, "interval": 1})
			return
		}
		w.WriteHeader(418)
	}))
	defer srv.Close()
	p := &Provider{Service: "trakt", ClientID: "ID", ClientSecret: "S", BaseURL: srv.URL}
	c, _ := p.Start(context.Background())
	fast(p, c)
	if _, err := p.Wait(context.Background(), c); err != ErrDenied {
		t.Fatalf("got %v", err)
	}
}

func TestSimklOAuth2DeviceFlow(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/oauth2/device":
			if r.Method != "POST" || r.PostForm.Get("client_id") != "SID" || r.PostForm.Get("scope") != "media:read media:write" {
				t.Errorf("device %s %v", r.Method, r.PostForm)
			}
			json.NewEncoder(w).Encode(map[string]any{"device_code": "DC", "user_code": "MQ3A-1ZKJ",
				"verification_uri": "https://simkl.com/pin", "verification_uri_complete": "https://simkl.com/pin?user_code=MQ3A-1ZKJ",
				"expires_in": 900, "interval": 5})
		case "/oauth2/token":
			if r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" || r.PostForm.Get("device_code") != "DC" {
				t.Errorf("token %v", r.PostForm)
			}
			w.WriteHeader(400)
			switch polls.Add(1) {
			case 1:
				json.NewEncoder(w).Encode(map[string]string{"error": "authorization_pending"})
			case 2:
				json.NewEncoder(w).Encode(map[string]string{"error": "slow_down"})
			default:
				w.WriteHeader(200)
				json.NewEncoder(w).Encode(map[string]any{"access_token": "SAT", "token_type": "bearer", "scope": "media:read media:write", "expires_in": 604800})
			}
		case "/users/settings":
			json.NewEncoder(w).Encode(map[string]any{"user": map[string]string{"name": "Ed"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	p := &Provider{Service: "simkl", ClientID: "SID", BaseURL: srv.URL}
	c, err := p.Start(context.Background())
	if err != nil || c.UserCode != "MQ3A-1ZKJ" || c.URL != "https://simkl.com/pin" || c.Direct != "https://simkl.com/pin?user_code=MQ3A-1ZKJ" || c.pin {
		t.Fatalf("%+v %v", c, err)
	}
	fast(p, c)
	tok, err := p.Wait(context.Background(), c)
	if err != nil || tok.AccessToken != "SAT" || tok.Service != "simkl" || tok.Account != "Ed" || polls.Load() != 3 || !tok.CanWrite() || tok.ExpiresAt == 0 {
		t.Fatalf("%+v %v polls=%d", tok, err, polls.Load())
	}
}

// An older Simkl app knows only the PIN flow.
func TestSimklPinFlow(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/device" { // an older app: Simkl refuses the new flow
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized_client"})
			return
		}
		if r.URL.Query().Get("client_id") != "SID" && r.URL.Path != "/users/settings" {
			t.Errorf("no client_id on %s", r.URL)
		}
		switch {
		case r.URL.Path == "/oauth/pin":
			json.NewEncoder(w).Encode(map[string]any{"result": "OK", "device_code": "D", "user_code": "XY12Z",
				"verification_url": "https://simkl.com/pin/", "expires_in": 900, "interval": 5})
		case r.URL.Path == "/oauth/pin/XY12Z":
			if polls.Add(1) < 2 {
				json.NewEncoder(w).Encode(map[string]any{"result": "KO", "message": "Authorization pending"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"result": "OK", "access_token": "SAT"})
		case r.URL.Path == "/users/settings" && r.Method == "GET":
			json.NewEncoder(w).Encode(map[string]any{"user": map[string]string{"name": "Ed"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	p := &Provider{Service: "simkl", ClientID: "SID", BaseURL: srv.URL}
	c, err := p.Start(context.Background())
	if err != nil || c.UserCode != "XY12Z" {
		t.Fatalf("%+v %v", c, err)
	}
	fast(p, c)
	tok, err := p.Wait(context.Background(), c)
	if err != nil || tok.AccessToken != "SAT" || tok.ExpiresAt != 0 || tok.Account != "Ed" {
		t.Fatalf("%+v %v", tok, err)
	}
}

func TestCodeExpires(t *testing.T) {
	now := time.Unix(0, 0)
	p := &Provider{Service: "simkl", ClientID: "SID", Now: func() time.Time { return now }}
	c := &Code{UserCode: "X", ExpiresAt: now.Add(-time.Second), interval: time.Millisecond}
	if _, err := p.Wait(context.Background(), c); err != ErrExpired {
		t.Fatalf("got %v", err)
	}
}

func TestSourceRenewsTraktBeforeItExpires(t *testing.T) {
	var refreshed atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/oauth/token" || body["refresh_token"] != "RT1" || body["grant_type"] != "refresh_token" {
			t.Errorf("%s %v", r.URL.Path, body)
		}
		refreshed.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"access_token": "AT2", "refresh_token": "RT2", "expires_in": 7776000, "created_at": time.Now().Unix()})
	}))
	defer srv.Close()
	dir := t.TempDir()
	p := &Provider{Service: "trakt", ClientID: "ID", ClientSecret: "S", BaseURL: srv.URL}
	Save(dir, &Token{Service: "trakt", ClientID: "ID", AccessToken: "AT1", RefreshToken: "RT1",
		ExpiresAt: time.Now().Add(2 * time.Hour).Unix(), Account: "ed"})
	src := Source(dir, p)
	if tok, err := src(context.Background()); err != nil || tok != "AT2" {
		t.Fatalf("%q %v", tok, err)
	}
	if tok, _ := src(context.Background()); tok != "AT2" || refreshed.Load() != 1 {
		t.Fatalf("renewed once: %q %d", tok, refreshed.Load())
	}
	saved, _ := Load(dir, "trakt")
	if saved.RefreshToken != "RT2" || saved.Account != "ed" {
		t.Fatalf("saved %+v", saved)
	}
	if fi, _ := os.Stat(Path(dir, "trakt")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 { // Windows has no Unix modes
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestNewNeedsAnApp(t *testing.T) {
	if p := (&Provider{Service: "trakt"}); p.base("/oauth/device/code") != "https://auth.trakt.tv" || p.base("/users/settings") != "https://api.trakt.tv" {
		t.Fatal("sign-in routes go to auth.trakt.tv, the rest to api.trakt.tv")
	}
	saved := [2]string{TraktClientID, SimklClientID}
	TraktClientID, SimklClientID = "", ""
	defer func() { TraktClientID, SimklClientID = saved[0], saved[1] }()
	if _, err := New("trakt", nil); err != ErrNoApp {
		t.Fatalf("no built-in app: %v", err)
	}
	env := map[string]string{"COUCHLOG_TRAKT_APP_ID": "id", "COUCHLOG_TRAKT_APP_SECRET": "s", "COUCHLOG_SIMKL_APP_ID": "sid"}
	get := func(n ...string) string { return env[n[0]] }
	if p, err := New("trakt", get); err != nil || p.ClientID != "id" || p.ClientSecret != "s" {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := New("trakt", func(n ...string) string { return map[string]string{"COUCHLOG_TRAKT_APP_ID": "id"}[n[0]] }); err != nil || p.ClientSecret != "" {
		t.Fatalf("an app with no secret is enough: %+v %v", p, err)
	}
	if p, err := New("simkl", get); err != nil || p.ClientID != "sid" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := New("letterboxd", get); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatal(err)
	}
}

func TestPlexPinFlow(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Client-Identifier") != "couchlog-x" || r.Header.Get("X-Plex-Product") != "Couchlog" {
			t.Errorf("headers %v", r.Header)
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v2/pins":
			r.ParseForm()
			if r.PostForm.Get("strong") != "false" { // a short code for plex.tv/link
				t.Errorf("form %v", r.PostForm)
			}
			json.NewEncoder(w).Encode(map[string]any{"id": 42, "code": "5WTT", "qr": "https://plex.tv/api/v2/pins/qr/5WTT", "expiresIn": 900, "authToken": nil})
		case r.URL.Path == "/api/v2/pins/42":
			if polls.Add(1) < 2 {
				json.NewEncoder(w).Encode(map[string]any{"id": 42, "authToken": nil})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"id": 42, "authToken": "PT"})
		case r.URL.Path == "/api/v2/user":
			if r.Header.Get("X-Plex-Token") != "PT" {
				w.WriteHeader(401)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"username": "gordo"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	p := &Provider{Service: "plex", ClientID: "couchlog-x", BaseURL: srv.URL}
	c, err := p.Start(context.Background())
	if err != nil || c.UserCode != "5WTT" || c.URL != "https://plex.tv/link" || c.QR == "" {
		t.Fatalf("%+v %v", c, err)
	}
	fast(p, c)
	tok, err := p.Wait(context.Background(), c)
	if err != nil || tok.AccessToken != "PT" || tok.Service != "plex" || tok.Account != "gordo" {
		t.Fatalf("%+v %v", tok, err)
	}
}
