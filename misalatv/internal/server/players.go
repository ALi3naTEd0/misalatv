package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/release"
	"github.com/ALi3naTEd0/misalatv/internal/source/players"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The video players of the computer MiSalaTV runs on (VLC, mpv…) are one
// device, turned on in Settings: what plays there is a file, so it is known
// by its name, and only a film or an episode is ever recorded.

const (
	playersName = "This computer"
	playersHost = "this-computer"
	vlcService  = "vlc" // the token file with VLC's web password
	vlcHost     = "127.0.0.1:8080"
)

// PlayersState is the players' part of Settings.
type PlayersState struct {
	On      bool   `json:"on"`
	OS      string `json:"os"`
	Desktop bool   `json:"desktop"` // the desktop's players can be asked (Linux)
	MPV     bool   `json:"mpv"`     // mpv is here: its script is put in place
	VLC     string `json:"vlc"`     // VLC's web interface: "" not needed, "off", "linked"
}

func (s *Server) playersDir() string { return filepath.Join(s.DataDir, "players") }

func (s *Server) playersOn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.Config.Devices, func(d config.Device) bool { return d.Kind == "player" })
}

func (s *Server) vlcWeb() *players.Web {
	if t, _ := auth.Load(s.Config.TokenDir(), vlcService); t != nil {
		return &players.Web{Host: vlcHost, Password: t.AccessToken}
	}
	return nil
}

func (s *Server) playersState() PlayersState {
	st := PlayersState{On: s.playersOn(), OS: runtime.GOOS, Desktop: players.HasDesktop(), MPV: players.HasMPV()}
	if !st.Desktop {
		st.VLC = "off"
		if s.vlcWeb() != nil {
			st.VLC = "linked"
		}
	}
	return st
}

func (s *Server) playersSource(id int64) *players.Source {
	src := &players.Source{DeviceID: id, StateDir: s.playersDir(), Log: s.Log.With("device", playersName), Recognize: s.recognizeFile}
	if !players.HasDesktop() {
		src.Web = s.vlcWeb()
	}
	if players.HasMPV() {
		// again at each start: a new version may bring a new script
		if err := players.InstallMPV(s.playersDir()); err != nil {
			s.Log.Warn("mpv's script was not written", "err", err)
		}
	}
	return src
}

// recognizeFile says what a file is, and whether it is worth recording: one
// identified, or one named as films and episodes are, which waits for you to
// say which. Anything else (a home video) is left alone.
func (s *Server) recognizeFile(ctx context.Context, p players.Play) (model.Hint, bool, error) {
	var failed error
	read := []release.Name{release.Parse(p.File)}
	if p.Title != "" && p.Title != p.File {
		read = append(read, release.Parse(p.Title)) // the title inside the file, when its name says nothing
	}
	if s.Ident != nil {
		lctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		for _, n := range read {
			it, err := s.Ident.File(lctx, store.LocalUserID, p.App.ID, n, p.Length)
			if err != nil {
				failed = err
				break
			}
			if it != nil {
				s.exactSeen(p.File, it.Identity)
				return model.Hint{Title: n.Hint()}, true, nil
			}
		}
	}
	for _, n := range read {
		// shorter than half of what a film or an episode lasts: a sample
		if n.Release && p.Length >= 10*time.Minute {
			return model.Hint{Title: n.Hint()}, true, failed
		}
	}
	return model.Hint{}, false, failed
}

// SetPlayers starts or stops following this computer's players.
func (s *Server) SetPlayers(ctx context.Context, on bool) error {
	if on == s.playersOn() {
		return nil
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return errors.New("the server is not running")
	}
	d := config.Device{Kind: "player", Name: playersName, Host: playersHost}
	if on {
		s.Config.Devices = append(s.Config.Devices, d)
	} else {
		s.Config.Devices = slices.DeleteFunc(s.Config.Devices, func(d config.Device) bool { return d.Kind == "player" })
	}
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return fmt.Errorf("could not save the settings: %w", err)
		}
	}
	s.Log.Info("players on this computer", "on", on)
	if on {
		return s.startDevice(runCtx, wg, d)
	}
	if err := players.RemoveMPV(); err != nil {
		s.Log.Warn("mpv's script was not removed", "err", err)
	}
	_ = auth.Remove(s.Config.TokenDir(), vlcService)
	s.restartSoon()
	return nil
}

// LinkVLC checks VLC's web password and keeps it.
func (s *Server) LinkVLC(ctx context.Context, password string) error {
	if password == "" {
		return errors.New("type the password you gave VLC")
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := (&players.Web{Host: vlcHost, Password: password}).Check(cctx)
	switch {
	case errors.Is(err, players.ErrPassword):
		return errors.New("VLC refused that password")
	case errors.Is(err, players.ErrNotVLC):
		return errors.New("another program uses VLC's port (8080)")
	case err != nil:
		return errors.New("VLC is not answering: open it, with its Web interface on")
	}
	if err := auth.Save(s.Config.TokenDir(), &auth.Token{Service: vlcService, AccessToken: password}); err != nil {
		return err
	}
	if !s.playersOn() {
		return s.SetPlayers(ctx, true)
	}
	s.restartSoon()
	return nil
}

// restartSoon restarts MiSalaTV once the answer has gone out.
func (s *Server) restartSoon() {
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.Restart()
		}()
	}
}

func (s *Server) playersRoutes(mux *http.ServeMux) {
	state := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.playersState())
	}
	mux.HandleFunc("GET /api/v1/players", func(w http.ResponseWriter, r *http.Request) { state(w) })
	mux.HandleFunc("PUT /api/v1/players", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			On *bool `json:"on"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.On == nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.SetPlayers(r.Context(), *b.On); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state(w)
	})
	mux.HandleFunc("POST /api/v1/players/vlc", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.LinkVLC(r.Context(), strings.TrimSpace(b.Password)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state(w)
	})
}
