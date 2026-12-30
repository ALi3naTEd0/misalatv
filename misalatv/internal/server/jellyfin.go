package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/jellyfin"
	"github.com/ALi3naTEd0/misalatv/internal/source/kodi"
	"github.com/ALi3naTEd0/misalatv/internal/source/players"
)

// Jellyfin is linked like a TV: MiSalaTV asks the server for a Quick
// Connect code, you allow it in Jellyfin (your profile → Quick Connect), and
// MiSalaTV follows what that user streams to any Jellyfin app. One server.

const jellyfinName = "Jellyfin"

// JellyfinState is the dashboard's view of the link.
type JellyfinState struct {
	State string `json:"state"` // off, waiting, linked, error
	URL   string `json:"url,omitempty"`
	Code  string `json:"code,omitempty"`
	User  string `json:"user,omitempty"`
	Error string `json:"error,omitempty"`
}

type jellyfinLink struct {
	mu     sync.Mutex
	st     JellyfinState
	cancel context.CancelFunc
	seen   map[string]model.Identity    // what each item played is, by its id
	last   map[string]model.Observation // each app source's last play, by app
}

// jellyfinItem is what a Jellyfin or Kodi session, or a file on this
// computer, played, exactly, or nil.
func (s *Server) jellyfinItem(ctx context.Context, sess *model.Session) *model.Item {
	if (sess.App.ID != jellyfin.App.ID && sess.App.ID != jellyfin.EmbyApp.ID && sess.App.ID != kodi.App.ID && !players.IsPlayer(sess.App.ID)) || sess.MediaID == "" {
		return nil
	}
	s.jf.mu.Lock()
	id, ok := s.jf.seen[sess.MediaID]
	s.jf.mu.Unlock()
	if !ok {
		return nil
	}
	return s.plexItem(ctx, id)
}

// jellyfinDevice is the linked server, if any.
func (s *Server) jellyfinDevice() (config.Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		if d.Kind == "jellyfin" {
			return d, true
		}
	}
	return config.Device{}, false
}

func (s *Server) jellyfinSource(d config.Device, id int64) *jellyfin.Source {
	key := ""
	if t, _ := auth.Load(s.Config.TokenDir(), "jellyfin"); t != nil {
		key = t.AccessToken
	}
	return &jellyfin.Source{URL: d.Host, Key: key, User: d.ID, DeviceID: id, Log: s.Log.With("device", d.Name),
		Seen: s.exactSeen}
}

// jellyfinURL cleans what was typed: a bare address gets Jellyfin's port.
func jellyfinURL(v string) (string, error) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	if v == "" {
		v = "http://127.0.0.1:8096"
	}
	if !strings.Contains(v, "://") {
		v = "http://" + v
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || !reHost.MatchString(u.Host) {
		return "", errors.New("write Jellyfin's address, like 192.168.1.10:8096")
	}
	if u.Port() == "" && u.Scheme == "http" {
		u.Host += ":8096"
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

func (s *Server) jellyfinState() JellyfinState {
	if d, ok := s.jellyfinDevice(); ok {
		st := JellyfinState{State: "linked", URL: d.Host}
		if t, _ := auth.Load(s.Config.TokenDir(), "jellyfin"); t != nil {
			st.User = t.Account
		}
		return st
	}
	s.jf.mu.Lock()
	defer s.jf.mu.Unlock()
	if s.jf.st.State == "" {
		return JellyfinState{State: "off"}
	}
	return s.jf.st
}

// LinkJellyfin asks the server at addr for a Quick Connect code and waits,
// in the background, until it is allowed there.
func (s *Server) LinkJellyfin(ctx context.Context, addr string) (JellyfinState, error) {
	if _, ok := s.jellyfinDevice(); ok {
		return s.jellyfinState(), errors.New("Jellyfin is already linked: remove it first")
	}
	base, err := jellyfinURL(addr)
	if err != nil {
		return JellyfinState{}, err
	}
	q, err := jellyfin.StartQuick(ctx, nil, base)
	if err != nil {
		if errors.Is(err, jellyfin.ErrQuickConnectOff) {
			return JellyfinState{}, err
		}
		return JellyfinState{}, errors.New("Jellyfin is not answering at " + base)
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	s.mu.Unlock()
	if runCtx == nil {
		return JellyfinState{}, errors.New("the server is not running")
	}
	wctx, cancel := context.WithTimeout(runCtx, 10*time.Minute)
	s.jf.mu.Lock()
	if s.jf.cancel != nil {
		s.jf.cancel()
	}
	s.jf.cancel = cancel
	s.jf.st = JellyfinState{State: "waiting", URL: base, Code: q.Code}
	st := s.jf.st
	s.jf.mu.Unlock()
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		signed, err := q.Wait(wctx, nil)
		if err == nil {
			err = s.jellyfinLinked(runCtx, wg, base, signed)
		}
		s.jf.mu.Lock()
		defer s.jf.mu.Unlock()
		if s.jf.st.Code != q.Code { // a newer request replaced this one
			return
		}
		switch {
		case err == nil:
			s.jf.st = JellyfinState{}
		case errors.Is(err, context.DeadlineExceeded):
			s.jf.st = JellyfinState{State: "error", URL: base, Error: "The code expired; ask for a new one."}
		case errors.Is(err, context.Canceled):
		default:
			s.Log.Info("Jellyfin link failed", "err", err)
			s.jf.st = JellyfinState{State: "error", URL: base, Error: err.Error()}
		}
	}()
	return st, nil
}

func (s *Server) jellyfinLinked(ctx context.Context, wg *sync.WaitGroup, base string, signed jellyfin.Signed) error {
	if err := auth.Save(s.Config.TokenDir(), &auth.Token{Service: "jellyfin", AccessToken: signed.Token, Account: signed.User}); err != nil {
		return err
	}
	d := config.Device{Kind: "jellyfin", Name: jellyfinName, Host: base, ID: signed.UserID}
	s.mu.Lock()
	s.Config.Devices = append(s.Config.Devices, d)
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return err
		}
	}
	s.setModel(hostOnly(base), "Jellyfin · "+signed.User)
	s.Log.Info("Jellyfin linked", "url", base, "user", signed.User)
	return s.startDevice(ctx, wg, d)
}

// UnlinkJellyfin forgets the server and its sign-in; MiSalaTV restarts.
func (s *Server) UnlinkJellyfin(ctx context.Context) error {
	s.jf.mu.Lock()
	if s.jf.cancel != nil {
		s.jf.cancel()
	}
	s.jf.st = JellyfinState{}
	s.jf.mu.Unlock()
	if _, ok := s.jellyfinDevice(); !ok {
		return nil
	}
	s.mu.Lock()
	s.Config.Devices = slices.DeleteFunc(s.Config.Devices, func(d config.Device) bool { return d.Kind == "jellyfin" })
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return err
		}
	}
	if err := auth.Remove(s.Config.TokenDir(), "jellyfin"); err != nil {
		return err
	}
	s.Log.Info("Jellyfin removed")
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.Restart()
		}()
	}
	return nil
}

// setModel is the line shown under a device's name.
func (s *Server) setModel(host, label string) {
	s.mu.Lock()
	if s.models == nil {
		s.models = map[string]string{}
	}
	s.models[host] = label
	b, _ := json.MarshalIndent(s.models, "", " ")
	s.mu.Unlock()
	if s.DataDir != "" {
		_ = os.WriteFile(filepath.Join(s.DataDir, "models.json"), b, 0o600)
	}
}

func (s *Server) jellyfinRoutes(mux *http.ServeMux) {
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/jellyfin", func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.jellyfinState())
	})
	mux.HandleFunc("POST /api/v1/jellyfin/link", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		st, err := s.LinkJellyfin(r.Context(), b.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, st)
	})
	mux.HandleFunc("DELETE /api/v1/jellyfin", func(w http.ResponseWriter, r *http.Request) {
		if err := s.UnlinkJellyfin(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		reply(w, JellyfinState{State: "off"})
	})
}
