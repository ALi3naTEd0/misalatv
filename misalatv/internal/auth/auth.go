// Package auth signs MiSalaTV in to Trakt, Simkl and Plex with its own apps,
// the way a TV does: MiSalaTV shows a short code, you type it on the service's
// page from any phone or computer, and the token arrives. No password ever
// passes through MiSalaTV, and no file has to be edited.
package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MiSalaTV's own apps. The client IDs are public (every request carries
// them). Trakt apps made since October 2026 have no secret (PKCE / device
// code with the client ID alone); an older app's secret can be given as
// MISALATV_TRAKT_APP_SECRET.
var (
	TraktClientID     = "Sd7fX2HZJCthOc5-jzqenr8jwgYei6Fh7VPfFFitwfw"
	TraktClientSecret = ""
	SimklClientID     = "97e80d56b3a75c76119dee21c12ebb3f89862ddf0203bff32467f168f5bd1e51"
)

// slowStep is what a "slow down" adds to the wait between asks (RFC 8628).
var slowStep = 5 * time.Second

// Services MiSalaTV can sign in to.
var Services = []string{"trakt", "simkl"}

// Token is a sign-in, saved in its own file (0600).
type Token struct {
	Service      string `json:"service"`
	ClientID     string `json:"client_id"` // the app that holds it: requests must name the same one
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresAt    int64  `json:"expires_at,omitempty"` // Unix seconds; 0 = does not expire (Simkl)
	Account      string `json:"account,omitempty"`    // the user's name there, to show
	Scope        string `json:"scope,omitempty"`      // what it allows, when the service says (Simkl)
}

// CanWrite says whether the sign-in may send to your history. Simkl grants
// read only unless media:write was asked for; Trakt and Plex have no scopes.
func (t *Token) CanWrite() bool {
	return t.Service != "simkl" || strings.Contains(t.Scope, "media:write")
}

// Code is what you type on the service's page.
type Code struct {
	UserCode  string    `json:"user_code"`
	URL       string    `json:"url"`              // where to type it
	Direct    string    `json:"direct,omitempty"` // the same page with the code filled in, when the service has one
	QR        string    `json:"qr,omitempty"`     // an image of a QR code that opens it (Plex)
	ExpiresAt time.Time `json:"expires_at"`

	device   string
	interval time.Duration
	pin      bool // Simkl's older PIN flow (apps made before its OAuth 2.0 ones)
}

// Errors a sign-in ends with.
var (
	ErrExpired = errors.New("the code expired before it was entered: start again")
	ErrDenied  = errors.New("access was denied on the service's page")
	ErrNoApp   = errors.New("this copy of misala.tv has no app registered for that service")
)

// Provider is one service's sign-in.
type Provider struct {
	Service      string
	ClientID     string
	ClientSecret string // Trakt only
	BaseURL      string // "" = the service's API
	HTTP         *http.Client
	Now          func() time.Time
}

// New is MiSalaTV's app for service, with secret overriding the built-in
// values when they are set (an app of your own, or a local build).
func New(service string, secret func(...string) string) (*Provider, error) {
	p := &Provider{Service: service}
	env := func(name string) string {
		if secret == nil {
			return ""
		}
		return secret(name)
	}
	switch service {
	case "trakt":
		p.ClientID, p.ClientSecret = first(env("MISALATV_TRAKT_APP_ID"), TraktClientID), first(env("MISALATV_TRAKT_APP_SECRET"), TraktClientSecret)
		if p.ClientID == "" {
			return nil, ErrNoApp
		}
	case "simkl":
		p.ClientID = first(env("MISALATV_SIMKL_APP_ID"), SimklClientID)
		if p.ClientID == "" {
			return nil, ErrNoApp
		}
	case "plex":
		// Plex needs no registered app: ClientID is this copy's own
		// identifier, which the caller sets (Plex lists it under your
		// authorized devices).
	default:
		return nil, fmt.Errorf("auth: unknown service %q", service)
	}
	return p, nil
}

func first(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// base is the API; Trakt's sign-in routes (/oauth/…) live on auth.trakt.tv.
func (p *Provider) base(path string) string {
	if p.BaseURL != "" {
		return strings.TrimRight(p.BaseURL, "/")
	}
	switch p.Service {
	case "trakt":
		if strings.HasPrefix(path, "/oauth/") {
			return "https://auth.trakt.tv"
		}
		return "https://api.trakt.tv"
	case "plex":
		return "https://plex.tv"
	}
	return "https://api.simkl.com"
}

// withSecret adds the client secret to a Trakt sign-in body, for the older
// apps that have one.
func (p *Provider) withSecret(m map[string]string) map[string]string {
	if p.ClientSecret != "" {
		m["client_secret"] = p.ClientSecret
	}
	return m
}

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Provider) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// call sends a request and decodes a JSON answer; it returns the status
// so the device flow can read Trakt's "still waiting" codes.
func (p *Provider) call(ctx context.Context, method, path string, body any, token string, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base(path)+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	p.headers(req, token)
	res, err := p.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if out != nil && res.StatusCode < 300 && len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			return res.StatusCode, fmt.Errorf("%s: %w", p.Service, err)
		}
	}
	return res.StatusCode, nil
}

// headers name MiSalaTV's app (and the token) the way each service wants.
func (p *Provider) headers(req *http.Request, token string) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "MiSalaTV")
	switch p.Service {
	case "trakt":
		req.Header.Set("trakt-api-key", p.ClientID)
		req.Header.Set("trakt-api-version", "2")
	case "simkl":
		req.Header.Set("simkl-api-key", p.ClientID)
	case "plex":
		req.Header.Set("X-Plex-Product", "MiSalaTV")
		req.Header.Set("X-Plex-Client-Identifier", p.ClientID)
		if token != "" {
			req.Header.Set("X-Plex-Token", token)
		}
		return
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

// form posts a form (OAuth 2.0 device flow, RFC 8628) and decodes the
// JSON answer whatever the status: errors come as {"error": …}.
func (p *Provider) form(ctx context.Context, path string, v url.Values, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", p.base(path)+path, strings.NewReader(v.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p.headers(req, "")
	res, err := p.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if len(bytes.TrimSpace(b)) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			return res.StatusCode, fmt.Errorf("%s: %w", p.Service, err)
		}
	}
	return res.StatusCode, nil
}

// oauth2 is an RFC 8628 / RFC 6749 token answer.
type oauth2 struct {
	Error        string `json:"error"`
	Scope        string `json:"scope"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	CreatedAt    int64  `json:"created_at"`
}

// codeAnswer is a device-code answer, from either flow.
type codeAnswer struct {
	Result          string `json:"result"`
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"` // Trakt, Simkl PIN
	VerificationURI string `json:"verification_uri"` // RFC 8628
	Complete        string `json:"verification_uri_complete"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// Start asks the service for a code.
func (p *Provider) Start(ctx context.Context) (*Code, error) {
	if p.Service == "plex" {
		return p.plexStart(ctx)
	}
	var r codeAnswer
	var st int
	var err error
	pin := false
	if p.Service == "trakt" {
		st, err = p.call(ctx, "POST", "/oauth/device/code", map[string]string{"client_id": p.ClientID}, "", &r)
	} else {
		// Simkl's OAuth 2.0 apps use the standard device flow; older apps
		// only know the PIN one.
		// without a scope Simkl grants read only: sending to your history and
		// scrobbling need media:write (which includes read)
		st, err = p.form(ctx, "/oauth2/device", url.Values{"client_id": {p.ClientID}, "scope": {"media:read media:write"}}, &r)
		if err == nil && (st >= 300 || r.UserCode == "") {
			r, pin = codeAnswer{}, true
			st, err = p.call(ctx, "GET", "/oauth/pin?"+url.Values{"client_id": {p.ClientID}}.Encode(), nil, "", &r)
		}
	}
	if err != nil {
		return nil, err
	}
	if r.VerificationURL == "" {
		r.VerificationURL = r.VerificationURI
	}
	if st >= 300 || r.UserCode == "" {
		return nil, fmt.Errorf("%s did not give a code (HTTP %d): is the app's client ID right?", p.Service, st)
	}
	if r.Interval <= 0 {
		r.Interval = 5
	}
	if r.ExpiresIn <= 0 {
		r.ExpiresIn = 600
	}
	if r.VerificationURL == "" {
		r.VerificationURL = map[string]string{"trakt": "https://trakt.tv/activate", "simkl": "https://simkl.com/pin/"}[p.Service]
	}
	return &Code{UserCode: r.UserCode, URL: r.VerificationURL, Direct: r.Complete, ExpiresAt: p.now().Add(time.Duration(r.ExpiresIn) * time.Second),
		device: r.DeviceCode, interval: time.Duration(r.Interval) * time.Second, pin: pin}, nil
}

// Wait asks every few seconds until the code is entered, denied or expired.
func (p *Provider) Wait(ctx context.Context, c *Code) (*Token, error) {
	every := c.interval
	for {
		if p.now().After(c.ExpiresAt) {
			return nil, ErrExpired
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(every):
		}
		tok, slow, err := p.poll(ctx, c)
		switch {
		case err != nil:
			return nil, err
		case tok != nil:
			tok.Account = p.Account(ctx, tok)
			return tok, nil
		case slow:
			every += slowStep
		}
	}
}

// plexStart asks plex.tv for a short code (a "PIN") to type on plex.tv/link.
func (p *Provider) plexStart(ctx context.Context) (*Code, error) {
	if p.ClientID == "" {
		return nil, errors.New("plex: no client identifier")
	}
	var r struct {
		ID        int64  `json:"id"`
		Code      string `json:"code"`
		QR        string `json:"qr"`
		ExpiresIn int    `json:"expiresIn"`
	}
	st, err := p.form(ctx, "/api/v2/pins", url.Values{"strong": {"false"}}, &r)
	if err != nil {
		return nil, err
	}
	if st >= 300 || r.Code == "" {
		return nil, fmt.Errorf("plex did not give a code (HTTP %d)", st)
	}
	if r.ExpiresIn <= 0 {
		r.ExpiresIn = 900
	}
	return &Code{UserCode: r.Code, URL: "https://plex.tv/link", QR: r.QR,
		ExpiresAt: p.now().Add(time.Duration(r.ExpiresIn) * time.Second),
		device:    fmt.Sprint(r.ID), interval: 2 * time.Second}, nil
}

// poll is one ask: a token, nothing yet, or an end.
func (p *Provider) poll(ctx context.Context, c *Code) (tok *Token, slow bool, err error) {
	if p.Service == "plex" {
		var r struct {
			AuthToken string `json:"authToken"`
		}
		st, err := p.call(ctx, "GET", "/api/v2/pins/"+c.device, nil, "", &r)
		switch {
		case err != nil || st >= 500:
			return nil, false, nil
		case st == 404:
			return nil, false, ErrExpired
		case r.AuthToken != "":
			return &Token{Service: "plex", ClientID: p.ClientID, AccessToken: r.AuthToken}, false, nil
		}
		return nil, false, nil
	}
	if p.Service == "trakt" {
		var r struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			ExpiresIn    int64  `json:"expires_in"`
			CreatedAt    int64  `json:"created_at"`
		}
		st, err := p.call(ctx, "POST", "/oauth/device/token",
			p.withSecret(map[string]string{"code": c.device, "client_id": p.ClientID}), "", &r)
		if err != nil {
			return nil, false, nil // the network: ask again
		}
		switch st {
		case 200:
			return p.traktToken(r.AccessToken, r.RefreshToken, r.CreatedAt, r.ExpiresIn), false, nil
		case 400:
			return nil, false, nil // waiting for you
		case 429:
			return nil, true, nil
		case 404, 409, 410:
			return nil, false, ErrExpired
		case 418:
			return nil, false, ErrDenied
		default:
			return nil, false, fmt.Errorf("trakt answered HTTP %d", st)
		}
	}
	if !c.pin {
		var r oauth2
		st, err := p.form(ctx, "/oauth2/token", url.Values{"client_id": {p.ClientID}, "device_code": {c.device},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, &r)
		if err != nil || st >= 500 {
			return nil, false, nil // the network: ask again
		}
		switch {
		case r.AccessToken != "":
			return p.oauthToken(r), false, nil
		case r.Error == "authorization_pending":
			return nil, false, nil
		case r.Error == "slow_down":
			return nil, true, nil
		case r.Error == "access_denied":
			return nil, false, ErrDenied
		case r.Error == "expired_token":
			return nil, false, ErrExpired
		default:
			return nil, false, fmt.Errorf("simkl answered HTTP %d %s", st, r.Error)
		}
	}
	var r struct {
		Result      string `json:"result"`
		Message     string `json:"message"`
		AccessToken string `json:"access_token"`
	}
	st, err := p.call(ctx, "GET", "/oauth/pin/"+url.PathEscape(c.UserCode)+"?"+url.Values{"client_id": {p.ClientID}}.Encode(), nil, "", &r)
	if err != nil || st >= 500 {
		return nil, false, nil
	}
	if r.AccessToken != "" {
		return &Token{Service: "simkl", ClientID: p.ClientID, AccessToken: r.AccessToken}, false, nil
	}
	if strings.Contains(strings.ToLower(r.Message), "slow") {
		return nil, true, nil
	}
	if st >= 400 {
		return nil, false, ErrExpired
	}
	return nil, false, nil
}

// oauthToken is a Simkl OAuth 2.0 token: it may expire and come with a
// refresh token, like Trakt's.
func (p *Provider) oauthToken(r oauth2) *Token {
	t := p.traktToken(r.AccessToken, r.RefreshToken, r.CreatedAt, r.ExpiresIn)
	t.Service, t.Scope = p.Service, r.Scope
	return t
}

func (p *Provider) traktToken(access, refresh string, created, expiresIn int64) *Token {
	if created == 0 {
		created = p.now().Unix()
	}
	t := &Token{Service: "trakt", ClientID: p.ClientID, AccessToken: access, RefreshToken: refresh}
	if expiresIn > 0 {
		t.ExpiresAt = created + expiresIn
	}
	return t
}

// Refresh renews a Trakt token with its refresh token (single use: the new
// one replaces it).
func (p *Provider) Refresh(ctx context.Context, t *Token) (*Token, error) {
	if t.RefreshToken == "" {
		return t, nil
	}
	if p.Service == "simkl" {
		var r oauth2
		st, err := p.form(ctx, "/oauth2/token", url.Values{"client_id": {p.ClientID}, "refresh_token": {t.RefreshToken},
			"grant_type": {"refresh_token"}}, &r)
		if err != nil {
			return nil, err
		}
		if r.AccessToken == "" {
			return nil, fmt.Errorf("simkl did not renew the sign-in (HTTP %d %s): connect again from Set up", st, r.Error)
		}
		n := p.oauthToken(r)
		if n.RefreshToken == "" {
			n.RefreshToken = t.RefreshToken
		}
		if n.Scope == "" {
			n.Scope = t.Scope
		}
		n.Account = t.Account
		return n, nil
	}
	var r struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		CreatedAt    int64  `json:"created_at"`
	}
	st, err := p.call(ctx, "POST", "/oauth/token", p.withSecret(map[string]string{
		"refresh_token": t.RefreshToken, "client_id": p.ClientID,
		"redirect_uri": "urn:ietf:wg:oauth:2.0:oob", "grant_type": "refresh_token"}), "", &r)
	if err != nil {
		return nil, err
	}
	if st != 200 || r.AccessToken == "" {
		return nil, fmt.Errorf("trakt did not renew the sign-in (HTTP %d): connect again from Set up", st)
	}
	n := p.traktToken(r.AccessToken, r.RefreshToken, r.CreatedAt, r.ExpiresIn)
	n.Account = t.Account
	return n, nil
}

// Account is the user's name on the service, to show; "" if it does not say.
func (p *Provider) Account(ctx context.Context, t *Token) string {
	if p.Service == "plex" {
		var u struct {
			Username string `json:"username"`
			Title    string `json:"title"`
		}
		if st, err := p.call(ctx, "GET", "/api/v2/user", nil, t.AccessToken, &u); err != nil || st >= 300 {
			return ""
		}
		return first(u.Username, u.Title)
	}
	var r struct {
		User struct {
			Username string `json:"username"`
			Name     string `json:"name"`
		} `json:"user"`
	}
	if st, err := p.call(ctx, "GET", "/users/settings", nil, t.AccessToken, &r); err != nil || st >= 300 {
		return ""
	}
	return first(r.User.Username, r.User.Name)
}

// Path is where a service's sign-in is saved.
func Path(dir, service string) string { return filepath.Join(dir, "tokens", service+".json") }

// Load reads a saved sign-in; nil, nil when there is none.
func Load(dir, service string) (*Token, error) {
	b, err := os.ReadFile(Path(dir, service))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t Token
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("%s: %w", Path(dir, service), err)
	}
	if t.AccessToken == "" {
		return nil, nil
	}
	return &t, nil
}

// Save writes a sign-in readable only by you.
func Save(dir string, t *Token) error {
	p := Path(dir, t.Service)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Remove forgets a sign-in.
func Remove(dir, service string) error {
	err := os.Remove(Path(dir, service))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Source gives a valid access token for a saved sign-in, renewing one that
// expires (Trakt; Simkl's OAuth 2.0 tokens if they do) a day before, and
// saving the new one.
func Source(dir string, p *Provider) func(context.Context) (string, error) {
	var (
		mu        sync.Mutex
		askedName bool
	)
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		t, err := Load(dir, p.Service)
		if err != nil || t == nil {
			return "", fmt.Errorf("%s: not signed in (connect it from Set up): %v", p.Service, err)
		}
		if t.Account == "" && !askedName { // a sign-in saved without the name: ask once
			askedName = true
			if t.Account = p.Account(ctx, t); t.Account != "" {
				_ = Save(dir, t)
			}
		}
		if t.ExpiresAt == 0 || p.now().Add(24*time.Hour).Unix() < t.ExpiresAt {
			return t.AccessToken, nil
		}
		n, err := p.Refresh(ctx, t)
		if err != nil {
			if p.now().Unix() < t.ExpiresAt {
				return t.AccessToken, nil // still valid: try again on the next send
			}
			return "", err
		}
		if err := Save(dir, n); err != nil {
			return "", err
		}
		return n.AccessToken, nil
	}
}
