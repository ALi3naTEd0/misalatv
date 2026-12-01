package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/api"
	"github.com/ALi3naTEd0/couchlog/internal/auth"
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
	code, err := p.Start(ctx)
	if err != nil {
		return api.SignIn{}, api.ErrSetup{Msg: err.Error()}
	}
	run := &api.SignIn{Service: service, State: "waiting", UserCode: code.UserCode, URL: code.URL, Direct: code.Direct, ExpiresAt: code.ExpiresAt}
	si := &s.signIns
	si.mu.Lock()
	if si.runs == nil {
		si.runs = map[string]*api.SignIn{}
	}
	si.runs[service] = run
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
	return *run, nil
}

// signedIn saves a new sign-in and turns its service on.
func (s *Server) signedIn(ctx context.Context, tok *auth.Token) error {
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

// SignOut forgets Couchlog's own sign-in for service and stops sending
// there (a borrowed sign-in, if any, is used again when you turn it on).
func (s *Server) SignOut(ctx context.Context, service string) error {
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
