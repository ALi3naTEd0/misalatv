package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/source/browser"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// The browser extension is linked from the dashboard: the page (same
// site, so the usual guard lets it through) asks for a token and hands it
// to the extension, which then reports with it. Only the token's hash is
// kept, with the device it reports for.
const browsersSetting = "browser:tokens" // token hash → device name, as JSON

// browserEventsPath is where the extension reports. It comes from the
// extension, not from the dashboard's own page, so the cross-site guard
// lets it by: the token is what lets it in.
const browserEventsPath = "/api/v1/browser/events"

func (s *Server) browserTokens(ctx context.Context) map[string]string {
	out := map[string]string{}
	if v, err := s.Store.Setting(ctx, store.LocalUserID, browsersSetting, ""); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &out)
	}
	return out
}

// LinkBrowser adds a browser with the extension as a device and returns
// the token it reports with. A browser linked again (the extension was
// reinstalled) keeps its device, and its history, under the same name.
func (s *Server) LinkBrowser(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Browser"
	}
	if len([]rune(name)) > 60 {
		return "", errors.New("names are up to 60 characters")
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return "", errors.New("the server is not running")
	}
	var dev *config.Device
	for i := range s.Config.Devices {
		d := &s.Config.Devices[i]
		if strings.EqualFold(d.Name, name) {
			if d.Kind != "browser" {
				s.mu.Unlock()
				return "", fmt.Errorf("%s is already the name of another device", d.Name)
			}
			dev = d
		}
	}
	added := dev == nil
	if added {
		s.Config.Devices = append(s.Config.Devices, config.Device{Kind: "browser", Name: name, Host: "browser-" + randomID(6)})
		dev = &s.Config.Devices[len(s.Config.Devices)-1]
	}
	d, cfg := *dev, *s.Config
	s.mu.Unlock()
	if added {
		if s.ConfigPath != "" {
			if err := cfg.Save(s.ConfigPath); err != nil {
				return "", fmt.Errorf("could not save the settings: %w", err)
			}
		}
		if err := s.startDevice(runCtx, wg, d); err != nil {
			return "", err
		}
	}
	token := randomID(24)
	s.browserMu.Lock()
	defer s.browserMu.Unlock()
	toks := s.browserTokens(ctx)
	for h, n := range toks {
		if n == d.Name { // one token per browser: the new one replaces it
			delete(toks, h)
		}
	}
	toks[hashToken(token)] = d.Name
	b, _ := json.Marshal(toks)
	if err := s.Store.SetSetting(ctx, store.LocalUserID, browsersSetting, string(b)); err != nil {
		return "", err
	}
	s.Log.Info("browser linked", "name", d.Name, "new", added)
	return token, nil
}

// browserDevice is the device a token reports for, or 0.
func (s *Server) browserDevice(ctx context.Context, token string) (int64, string) {
	if token == "" {
		return 0, ""
	}
	s.browserMu.Lock()
	name := s.browserTokens(ctx)[hashToken(token)]
	s.browserMu.Unlock()
	if name == "" {
		return 0, ""
	}
	for _, t := range s.deviceTrackers() {
		if t.kind == "browser" && t.name == name {
			return t.id, name
		}
	}
	return 0, ""
}

// browserRoutes: linking (from the dashboard) and the extension's reports.
func (s *Server) browserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/browser/link", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
		tok, err := s.LinkBrowser(r.Context(), req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSONResp(w, map[string]string{"token": tok})
	})
	mux.HandleFunc("POST "+browserEventsPath, func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		id, name := s.browserDevice(r.Context(), strings.TrimSpace(tok))
		if id == 0 {
			http.Error(w, "this browser is not linked: open the extension and link it again", http.StatusUnauthorized)
			return
		}
		var ev browser.Event
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&ev); err != nil {
			http.Error(w, "bad report", http.StatusBadRequest)
			return
		}
		o, ok := ev.Observation(id, time.Now())
		if !ok {
			http.Error(w, "unknown site "+ev.Site, http.StatusBadRequest)
			return
		}
		if !s.browserHub.Send(o) {
			s.Log.Warn("browser report dropped", "device", name)
		}
		writeJSONResp(w, map[string]string{"device": name})
	})
}
