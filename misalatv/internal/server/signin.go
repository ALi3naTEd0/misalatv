package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// signIns are the Trakt / Simkl sign-ins started from the dashboard: one
// code per service at a time.
type signIns struct {
	mu   sync.Mutex
	runs map[string]*api.SignIn
}

// StartSignIn asks the service for a code and waits for it in the
// background; the dashboard shows the code and follows SignInStatus. When
// the code is entered the token is saved, the service is turned on and the
// server restarts to send there.
func (s *Server) StartSignIn(ctx context.Context, service string) (api.SignIn, error) {
	s.mu.Lock()
	cfg := *s.Config
	base := s.runCtx
	s.mu.Unlock()
	p, err := auth.New(service, cfg.Secret)
	if err != nil {
		return api.SignIn{}, api.ErrSetup{Msg: err.Error()}
	}
	if service == "plex" {
		if p.ClientID, err = s.installID(ctx); err != nil {
			return api.SignIn{}, err
		}
	}
	code, err := p.Start(ctx)
	if err != nil {
		return api.SignIn{}, api.ErrSetup{Msg: err.Error()}
	}
	run := &api.SignIn{Service: service, State: "waiting", UserCode: code.UserCode, URL: code.URL, Direct: code.Direct, QR: code.QR, ExpiresAt: code.ExpiresAt}
	si := &s.signIns
	si.mu.Lock()
	if si.runs == nil {
		si.runs = map[string]*api.SignIn{}
	}
	si.runs[service] = run
	now := *run // before anything below changes it
	si.mu.Unlock()
	if base == nil {
		base = context.Background()
	}
	go func() {
		wctx, cancel := context.WithDeadline(base, code.ExpiresAt.Add(time.Minute))
		defer cancel()
		tok, err := p.Wait(wctx, code)
		if err == nil {
			err = s.signedIn(wctx, tok)
		}
		si.mu.Lock()
		defer si.mu.Unlock()
		if si.runs[service] != run { // a newer code replaced this one
			return
		}
		if err != nil {
			run.State, run.Error = "error", err.Error()
			if errors.Is(err, auth.ErrExpired) {
				run.State = "expired"
			}
			s.Log.Warn("sign-in", "service", service, "err", err)
			return
		}
		run.State, run.Account = "connected", tok.Account
	}()
	return now, nil
}

// signedIn saves a new sign-in and turns its service on.
func (s *Server) signedIn(ctx context.Context, tok *auth.Token) error {
	if tok.Service == "plex" {
		// Your account first: with it a Plex title on the box is matched on
		// every server you play from, yours or shared, here or far away.
		s.mu.Lock()
		dir := s.Config.TokenDir()
		s.mu.Unlock()
		if err := auth.Save(dir, tok); err != nil {
			return fmt.Errorf("could not save the sign-in: %w", err)
		}
		s.Log.Info("signed in", "service", "plex", "account", tok.Account)
		// Then your own server, when it answers from here: linked too (its
		// history, and what you watch on other devices). None is fine.
		u, err := plexServerFor(ctx, tok.AccessToken, tok.ClientID)
		if err != nil {
			s.Log.Info("plex: no server of your own answers here; the account alone is used", "err", err)
			return nil
		}
		ch := api.SetupChange{}
		ch.Plex = &struct {
			URL    string `json:"url"`
			Token  string `json:"token"`
			Detect bool   `json:"detect"`
			Off    bool   `json:"off"`
		}{URL: u, Token: tok.AccessToken}
		_, err = s.ApplySetup(ctx, ch)
		return err
	}
	s.mu.Lock()
	dir := s.Config.TokenDir()
	s.mu.Unlock()
	if err := auth.Save(dir, tok); err != nil {
		return fmt.Errorf("could not save the sign-in: %w", err)
	}
	s.Log.Info("signed in", "service", tok.Service, "account", tok.Account)
	on := true
	ch := api.SetupChange{}
	if tok.Service == "trakt" {
		ch.Trakt = &on
	} else {
		ch.Simkl = &on
	}
	_, err := s.ApplySetup(ctx, ch) // saves the settings and restarts to send there
	return err
}

// SignInStatus is the last sign-in started for service.
func (s *Server) SignInStatus(service string) api.SignIn {
	si := &s.signIns
	si.mu.Lock()
	defer si.mu.Unlock()
	if r := si.runs[service]; r != nil {
		return *r
	}
	return api.SignIn{Service: service, State: "idle"}
}

// SignOut forgets MiSalaTV's own sign-in for service and stops sending
// there (a borrowed sign-in, if any, is used again when you turn it on).
func (s *Server) SignOut(ctx context.Context, service string) error {
	if service == "plex" {
		ch := api.SetupChange{}
		ch.Plex = &struct {
			URL    string `json:"url"`
			Token  string `json:"token"`
			Detect bool   `json:"detect"`
			Off    bool   `json:"off"`
		}{Off: true}
		_, err := s.ApplySetup(ctx, ch)
		return err
	}
	if !slices.Contains(auth.Services, service) {
		return api.ErrSetup{Msg: "unknown service " + service}
	}
	s.mu.Lock()
	dir := s.Config.TokenDir()
	s.mu.Unlock()
	if err := auth.Remove(dir, service); err != nil {
		return err
	}
	off := false
	ch := api.SetupChange{}
	if service == "trakt" {
		ch.Trakt = &off
	} else {
		ch.Simkl = &off
	}
	_, err := s.ApplySetup(ctx, ch)
	return err
}

// installID is this copy's own identifier for Plex (it lists MiSalaTV under
// your authorized devices by it), made once and kept.
func (s *Server) installID(ctx context.Context) (string, error) {
	id, err := s.Store.Setting(ctx, store.LocalUserID, "install_id", "")
	if err != nil || id != "" {
		return id, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id = "misalatv-" + hex.EncodeToString(b)
	return id, s.Store.SetSetting(ctx, store.LocalUserID, "install_id", id)
}

// plexServerFor finds the Plex server to use with a token from a Plex
// sign-in: the one on this computer when it answers, else your own server
// as plex.tv lists it, local addresses first.
func plexServerFor(ctx context.Context, token, clientID string) (string, error) {
	rs, err := plexResources(ctx, token, clientID)
	if err != nil {
		return "", err
	}
	var mine []plexServer
	for _, r := range rs {
		if !r.Owned || !strings.Contains(r.Provides, "server") || r.ID == "" {
			continue
		}
		p := plexServer{id: r.ID, uris: map[bool][]string{}}
		for _, c := range r.Connections {
			if !c.Relay {
				p.uris[c.Local] = append(p.uris[c.Local], c.URI)
			}
		}
		mine = append(mine, p)
	}
	return pickPlexServer(ctx, mine)
}

// plexServer is one of your Plex servers: its id and addresses.
type plexServer struct {
	id   string
	uris map[bool][]string // local → its addresses (no relays)
}

// pickPlexServer: this computer's Plex when it is one of yours (its
// machineIdentifier among your servers: a program squatting the port gets
// no token), else the first of yours that answers here.
func pickPlexServer(ctx context.Context, mine []plexServer) (string, error) {
	if id, err := plexIdentity(ctx, DefaultPlexURL); err == nil {
		for _, p := range mine {
			if p.id == id {
				return DefaultPlexURL, nil
			}
		}
	}
	for _, local := range []bool{true, false} {
		for _, p := range mine {
			for _, u := range p.uris[local] {
				if id, err := plexIdentity(ctx, u); err == nil && id == p.id {
					return u, nil
				}
			}
		}
	}
	return "", api.ErrSetup{Msg: "Signed in to Plex, but none of your Plex servers answers from this computer. Is Plex Media Server running?"}
}

// fillAccounts asks Trakt and Simkl for the account name of a sign-in saved
// without one, so Settings can say who is signed in.
func (s *Server) fillAccounts(ctx context.Context) {
	s.mu.Lock()
	cfg := *s.Config
	s.mu.Unlock()
	dir := cfg.TokenDir()
	for _, name := range auth.Services {
		t, err := auth.Load(dir, name)
		if err != nil || t == nil || t.Account != "" {
			continue
		}
		p := &auth.Provider{Service: name, ClientID: t.ClientID}
		if t.Account = p.Account(ctx, t); t.Account != "" {
			if err := auth.Save(dir, t); err == nil {
				s.Log.Info("signed-in account", "service", name, "account", t.Account)
			}
		}
	}
}
