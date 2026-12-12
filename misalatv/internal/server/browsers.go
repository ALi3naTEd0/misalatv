package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

// browserPairPath is where the extension in a browser of another computer
// asks to be linked (remote.askBrowser), and asks how it went.
const browserPairPath = "/api/v1/browser/pair"

func (s *Server) browserTokens(ctx context.Context) map[string]string {
	out := map[string]string{}
	if v, err := s.Store.Setting(ctx, store.LocalUserID, browsersSetting, ""); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &out)
	}
	return out
}

// browserOf is the browser device a token was given to, or "".
func (s *Server) browserOf(tok string) string {
	s.browserMu.Lock()
	defer s.browserMu.Unlock()
	return s.browserTokens(context.Background())[hashToken(tok)]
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

// LinkOtherBrowser links a browser of another computer, allowed with its
// code. Its name is the browser's family ("Chromium", "Firefox"; which one
// exactly and the system show under it); a second one gets a number, so it never takes the
// token of a browser already linked. again is the device it was linked as
// before (the extension remembers it): asking again keeps that device and
// its history.
func (s *Server) LinkOtherBrowser(ctx context.Context, name, again string) (string, string, error) {
	s.mu.Lock()
	taken := map[string]string{} // lower name → name
	for _, d := range s.Config.Devices {
		taken[strings.ToLower(d.Name)] = d.Name
	}
	s.mu.Unlock()
	pick := name
	// again only counts for a name this one could have got ("Chromium" or
	// "Chromium 2"): never another family's device
	sameKind := strings.EqualFold(again, name) || (len(again) > len(name)+1 && strings.EqualFold(again[:len(name)+1], name+" ") && strings.Trim(again[len(name)+1:], "0123456789") == "")
	if again != "" && sameKind && taken[strings.ToLower(again)] != "" && s.isBrowser(again) {
		pick = again
	} else {
		for n := 2; taken[strings.ToLower(pick)] != ""; n++ {
			pick = fmt.Sprintf("%s %d", name, n)
		}
	}
	tok, err := s.LinkBrowser(ctx, pick)
	return tok, pick, err
}

func (s *Server) isBrowser(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		if strings.EqualFold(d.Name, name) {
			return d.Kind == "browser"
		}
	}
	return false
}

// setBrowserModel keeps what browser a device is ("Google Chrome 143"),
// shown under its name like a TV's model, in models.json.
func (s *Server) setBrowserModel(id int64, label string) {
	label, _, _ = strings.Cut(label, " · ") // 0.1.16 added the system: not shown
	label = strings.TrimSpace(label)
	if label == "" || len(label) > 40 || strings.ContainsAny(label, "<>\"\n") {
		return
	}
	host := ""
	for _, t := range s.deviceTrackers() {
		if t.id == id {
			host = t.host
		}
	}
	s.mu.Lock()
	if host == "" || s.models[host] == label {
		s.mu.Unlock()
		return
	}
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
		// this computer's own dashboard only: a phone or laptop allowed in
		// links its browser with a code (askBrowser), which you see and can
		// take away; a token handed out here would outlive that device
		if rm := s.remote; rm != nil && !rm.owner(r) {
			http.Error(w, "link a browser of another computer from its extension, with a code", http.StatusForbidden)
			return
		}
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
		s.setBrowserModel(id, ev.Browser)
		s.setVersion(id, ev.Version)
		if !s.browserHub.Send(o) {
			s.Log.Warn("browser report dropped", "device", name)
		}
		writeJSONResp(w, map[string]string{"device": name})
	})
}
