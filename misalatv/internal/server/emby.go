package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/source/jellyfin"
)

// Emby speaks like Jellyfin (Jellyfin is its fork) but has no Quick
// Connect: it is linked with a user name and password, which go to Emby
// once; only the sign-in it gives back is kept. One server.

func (s *Server) embyDevice() (config.Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		if d.Kind == "emby" {
			return d, true
		}
	}
	return config.Device{}, false
}

func (s *Server) embySource(d config.Device, id int64) *jellyfin.Source {
	key := ""
	if t, _ := auth.Load(s.Config.TokenDir(), "emby"); t != nil {
		key = t.AccessToken
	}
	return &jellyfin.Source{URL: d.Host, Key: key, User: d.ID, Emby: true, DeviceID: id, Log: s.Log.With("device", d.Name), Seen: s.exactSeen}
}

// LinkEmby signs in to the Emby server at addr and starts following it.
func (s *Server) LinkEmby(ctx context.Context, addr, user, password string) (JellyfinState, error) {
	if _, ok := s.embyDevice(); ok {
		return JellyfinState{}, errors.New("Emby is already linked: remove it first")
	}
	base, err := jellyfinURL(addr) // the same default port, 8096
	if err != nil {
		return JellyfinState{}, errors.New(strings.Replace(err.Error(), "Jellyfin", "Emby", 1))
	}
	signed, err := jellyfin.SignIn(ctx, nil, base, strings.TrimSpace(user), password, true)
	if errors.Is(err, jellyfin.ErrBadSignIn) {
		return JellyfinState{}, errors.New("Emby refused that user name or password")
	}
	if err != nil {
		return JellyfinState{}, errors.New("Emby is not answering at " + base)
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	s.mu.Unlock()
	if runCtx == nil {
		return JellyfinState{}, errors.New("the server is not running")
	}
	if err := auth.Save(s.Config.TokenDir(), &auth.Token{Service: "emby", AccessToken: signed.Token, Account: signed.User}); err != nil {
		return JellyfinState{}, err
	}
	d := config.Device{Kind: "emby", Name: "Emby", Host: base, ID: signed.UserID}
	s.mu.Lock()
	s.Config.Devices = append(s.Config.Devices, d)
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return JellyfinState{}, err
		}
	}
	if err := s.startDevice(runCtx, wg, d); err != nil {
		return JellyfinState{}, err
	}
	s.Log.Info("Emby linked", "url", base, "user", signed.User)
	return JellyfinState{State: "linked", URL: base, User: signed.User}, nil
}

func (s *Server) embyState() JellyfinState {
	d, ok := s.embyDevice()
	if !ok {
		return JellyfinState{State: "off"}
	}
	st := JellyfinState{State: "linked", URL: d.Host}
	if t, _ := auth.Load(s.Config.TokenDir(), "emby"); t != nil {
		st.User = t.Account
	}
	return st
}

// UnlinkEmby forgets the server and its sign-in; MiSalaTV restarts.
func (s *Server) UnlinkEmby(ctx context.Context) error {
	if _, ok := s.embyDevice(); !ok {
		return nil
	}
	s.mu.Lock()
	s.Config.Devices = slices.DeleteFunc(s.Config.Devices, func(d config.Device) bool { return d.Kind == "emby" })
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return err
		}
	}
	if err := auth.Remove(s.Config.TokenDir(), "emby"); err != nil {
		return err
	}
	s.Log.Info("Emby removed")
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.Restart()
		}()
	}
	return nil
}

func (s *Server) embyRoutes(mux *http.ServeMux) {
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/emby", func(w http.ResponseWriter, r *http.Request) { reply(w, s.embyState()) })
	mux.HandleFunc("POST /api/v1/emby", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			URL      string `json:"url"`
			User     string `json:"user"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		st, err := s.LinkEmby(r.Context(), b.URL, b.User, b.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, st)
	})
	mux.HandleFunc("DELETE /api/v1/emby", func(w http.ResponseWriter, r *http.Request) {
		if err := s.UnlinkEmby(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		reply(w, JellyfinState{State: "off"})
	})
}
