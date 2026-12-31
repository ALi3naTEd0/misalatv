package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/kodi"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Kodi is added with the address, user and password of its web interface
// (Settings → Services → Control); the password stays in MiSalaTV's token
// folder, like a sign-in.

// kodiService is the token file of the Kodi at host.
func kodiService(host string) string {
	return "kodi-" + strings.NewReplacer(":", "_", "[", "", "]", "", "/", "_").Replace(host)
}

func (s *Server) kodiSource(d config.Device, id int64) *kodi.Source {
	src := &kodi.Source{Host: d.Host, DeviceID: id, Log: s.Log.With("device", d.Name), Seen: s.exactSeen}
	if t, _ := auth.Load(s.Config.TokenDir(), kodiService(d.Host)); t != nil {
		src.User, src.Password = t.Account, t.AccessToken
	}
	return src
}

// kodiHost cleans what was typed: Kodi's web port when none is given.
func kodiHost(v string) (string, error) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(v), "http://"), "https://"))
	v = strings.TrimRight(v, "/")
	if _, _, err := net.SplitHostPort(v); err != nil {
		v = net.JoinHostPort(v, "8080")
	}
	h, p, err := net.SplitHostPort(v)
	if n, _ := strconv.Atoi(p); err != nil || h == "" || n <= 0 || n > 65535 || !reHost.MatchString(v) {
		return "", errors.New("write Kodi's address, like 192.168.1.20:8080")
	}
	return v, nil
}

// AddKodi checks that Kodi answers with these, saves them and starts
// following it.
func (s *Server) AddKodi(ctx context.Context, host, user, password, name string) (int64, error) {
	host, err := kodiHost(host)
	if err != nil {
		return 0, err
	}
	user, name = strings.TrimSpace(user), strings.TrimSpace(name)
	if user == "" {
		user = "kodi"
	}
	if name == "" {
		name = "Kodi"
	}
	if len([]rune(name)) > 60 {
		return 0, errors.New("names are up to 60 characters")
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	src := &kodi.Source{Host: host, User: user, Password: password}
	version, err := src.Check(cctx)
	if errors.Is(err, kodi.ErrUnauthorized) {
		return 0, errors.New("Kodi refused that user or password (Settings → Services → Control)")
	}
	if err != nil {
		return 0, fmt.Errorf("Kodi is not answering at %s: turn on Settings → Services → Control → Allow remote control via HTTP", host)
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return 0, errors.New("the server is not running")
	}
	for _, d := range s.Config.Devices {
		if d.Host == host || strings.EqualFold(d.Name, name) {
			s.mu.Unlock()
			return 0, fmt.Errorf("%s (%s) is already added", d.Name, d.Host)
		}
	}
	s.mu.Unlock()
	if err := auth.Save(s.Config.TokenDir(), &auth.Token{Service: kodiService(host), AccessToken: password, Account: user}); err != nil {
		return 0, err
	}
	d := config.Device{Kind: "kodi", Name: name, Host: host}
	s.mu.Lock()
	s.Config.Devices = append(s.Config.Devices, d)
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return 0, fmt.Errorf("could not save the settings: %w", err)
		}
	}
	s.setModel(hostOnly(host), version)
	if err := s.startDevice(runCtx, wg, d); err != nil {
		return 0, err
	}
	s.Log.Info("Kodi added", "name", name, "host", host)
	return s.Store.EnsureDevice(ctx, store.LocalUserID, "kodi", name, host)
}

// RemoveKodi stops following a Kodi and forgets its password; MiSalaTV
// restarts.
func (s *Server) RemoveKodi(ctx context.Context, id int64) error {
	var host, name string
	for _, t := range s.deviceTrackers() {
		if t.id == id && t.kind == "kodi" {
			name = t.name
		}
	}
	if name == "" {
		return errors.New("that is not a Kodi misala.tv follows")
	}
	s.mu.Lock()
	s.Config.Devices = slices.DeleteFunc(s.Config.Devices, func(d config.Device) bool {
		if d.Kind == "kodi" && d.Name == name {
			host = d.Host
			return true
		}
		return false
	})
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return err
		}
	}
	_ = auth.Remove(s.Config.TokenDir(), kodiService(host))
	s.Log.Info("Kodi removed", "name", name)
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.Restart()
		}()
	}
	return nil
}

// exactSeen remembers what a Jellyfin or Kodi item is, by its media id.
func (s *Server) exactSeen(mediaID string, id model.Identity) {
	s.jf.mu.Lock()
	defer s.jf.mu.Unlock()
	if s.jf.seen == nil || len(s.jf.seen) > 500 {
		s.jf.seen = map[string]model.Identity{}
	}
	s.jf.seen[mediaID] = id
}

func (s *Server) kodiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/kodi", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Host     string `json:"host"`
			User     string `json:"user"`
			Password string `json:"password"`
			Name     string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		id, err := s.AddKodi(r.Context(), b.Host, b.User, b.Password, b.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int64{"id": id})
	})
	mux.HandleFunc("DELETE /api/v1/kodi/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err == nil {
			err = s.RemoveKodi(r.Context(), id)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
