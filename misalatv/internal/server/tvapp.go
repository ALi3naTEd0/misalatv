package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/source/androidtv"
	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/update"
)

// MiSalaTV's app on a TV (androidtv/ in the repo) reads what plays there
// from Android itself and sends it here, so the box needs no ADB, and what
// plays while this computer is off is kept on the TV and handed over when
// it is back.
const (
	tvPairPath   = "/api/v1/tv/pair"
	tvReportPath = "/api/v1/tv/report"
	// tvCertPath gives an app linked before HTTPS the certificate to pin,
	// vouched for with its own token
	tvCertPath = "/api/v1/tv/cert"
	tvAppsKey  = "tv_apps" // token hash → device name
	// tvAppGrace: after a start, ADB waits this long for a linked app to
	// hand over what it kept, so the box's history stays in order.
	tvAppGrace = 90 * time.Second
	maxTVBatch = 2000
)

// tvRelease is the TV app of this MiSalaTV's release, installed on the
// boxes over ADB (kept in DataDir/apps). A build made from the code (the
// AUR's misalatv-git) installs the one of the release it comes from.
func (s *Server) tvRelease() *androidtv.AppRelease {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tvRel == nil {
		s.tvRel = &androidtv.AppRelease{Version: update.Base(s.Version), Dir: filepath.Join(s.DataDir, "apps")}
	}
	return s.tvRel
}

func (s *Server) tvApps(ctx context.Context) map[string]string {
	out := map[string]string{}
	if v, err := s.Store.Setting(ctx, store.LocalUserID, tvAppsKey, ""); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &out)
	}
	return out
}

func (s *Server) tvAppLinked(name string) bool {
	s.tvMu.Lock()
	defer s.tvMu.Unlock()
	for _, n := range s.tvApps(context.Background()) {
		if n == name {
			return true
		}
	}
	return false
}

// tvFeed is the device's app feed, made once per device.
func (s *Server) tvFeed(name string, id int64, offWhenSilent bool) *androidtv.Local {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tvFeeds == nil {
		s.tvFeeds = map[string]*androidtv.Local{}
	}
	if l := s.tvFeeds[name]; l != nil {
		return l
	}
	l := androidtv.NewLocal(id)
	l.OffWhenSilent = offWhenSilent
	s.tvFeeds[name] = l
	return l
}

// LinkTVApp links the app on the TV at ip, allowed with its code. A box
// MiSalaTV already reads over ADB at that address keeps its device and its
// history: the app takes over from ADB. Any other TV becomes a device of
// its own, named after its model.
func (s *Server) LinkTVApp(ctx context.Context, model, ip string) (string, string, error) {
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return "", "", errors.New("the server is not running")
	}
	var dev *config.Device
	for i := range s.Config.Devices {
		d := &s.Config.Devices[i]
		if (d.Kind == "androidtv" && hostOnly(d.Host) == ip) || (d.Kind == "tvapp" && d.Host == ip) {
			dev = d
			break
		}
	}
	added := dev == nil
	if added {
		taken := map[string]bool{}
		for _, d := range s.Config.Devices {
			taken[strings.ToLower(d.Name)] = true
		}
		name := model
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s %d", model, n)
		}
		s.Config.Devices = append(s.Config.Devices, config.Device{Kind: "tvapp", Name: name, Host: ip})
		dev = &s.Config.Devices[len(s.Config.Devices)-1]
	}
	d, cfg := *dev, *s.Config
	s.mu.Unlock()
	if added {
		if s.ConfigPath != "" {
			if err := cfg.Save(s.ConfigPath); err != nil {
				return "", "", fmt.Errorf("could not save the settings: %w", err)
			}
		}
		if err := s.startDevice(runCtx, wg, d); err != nil {
			return "", "", err
		}
	}
	token, err := s.newAppToken(ctx, d.Name) // one app per TV: the new token replaces the old
	if err != nil {
		return "", "", err
	}
	s.Log.Info("TV app linked", "device", d.Name, "new", added)
	return token, d.Name, nil
}

// tvReadable is what a linked TV app may read for its own screen: what
// plays, Up next, For you, your list, finding a title, where it is and its
// images. No settings, history or approvals.
func tvReadable(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	switch p := r.URL.Path; p {
	case "/api/v1/now", "/api/v1/upnext", "/api/v1/foryou", "/api/v1/watchlist", "/api/v1/search":
		return true
	default:
		return strings.HasPrefix(p, "/api/v1/where/") || strings.HasPrefix(p, "/api/v1/art/")
	}
}

// tvDevice is the device of the TV app whose token the request carries.
func (s *Server) tvDevice(r *http.Request) string {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if tok = strings.TrimSpace(tok); tok == "" {
		return ""
	}
	s.tvMu.Lock()
	name := s.tvApps(r.Context())[hashToken(tok)]
	s.tvMu.Unlock()
	if name != "" {
		s.noteAppVersion(name, r.Header.Get(appVersionHeader))
	}
	return name
}

// tvReads lets in a linked TV or phone app for what it may do; each of
// the phone's own routes checks its token again.
func (s *Server) tvReads(r *http.Request) bool {
	if tvReadable(r) {
		return s.tvDevice(r) != ""
	}
	return phoneUses(r) && s.phoneDevice(r) != ""
}

func (s *Server) tvAppRoutes(mux *http.ServeMux) {
	// An app linked before MiSalaTV had a certificate asks for it once, over
	// plain HTTP, and checks it with its token (which only it and MiSalaTV
	// know): proof = HMAC-SHA256(token, "misalatv-cert:" + cert).
	mux.HandleFunc("GET "+tvCertPath, func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		rm := s.remote
		s.mu.Unlock()
		if tok = strings.TrimSpace(tok); tok == "" || (s.tvDevice(r) == "" && s.phoneDevice(r) == "") || rm == nil || rm.certFP == "" {
			http.Error(w, "this app is not linked: link it again from the app", http.StatusUnauthorized)
			return
		}
		m := hmac.New(sha256.New, []byte(tok))
		m.Write([]byte("misalatv-cert:" + rm.certFP))
		writeJSONResp(w, map[string]string{"cert": rm.certFP, "proof": hex.EncodeToString(m.Sum(nil))})
	})
	// The app reports a batch of snapshots in order, each with its time:
	// the latest one, or what it kept while this computer was off.
	mux.HandleFunc("POST "+tvReportPath, func(w http.ResponseWriter, r *http.Request) {
		name := s.tvDevice(r)
		s.mu.Lock()
		feed := s.tvFeeds[name]
		s.mu.Unlock()
		if name == "" || feed == nil {
			http.Error(w, "this TV is not linked: link it again from the app", http.StatusUnauthorized)
			return
		}
		var req struct {
			Snapshots []androidtv.Snapshot `json:"snapshots"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil || len(req.Snapshots) > maxTVBatch {
			http.Error(w, "bad report", http.StatusBadRequest)
			return
		}
		if n := len(req.Snapshots); n > 1 {
			s.Log.Info("TV app handed over what it kept", "device", name, "snapshots", n,
				"since", time.UnixMilli(req.Snapshots[0].At).Format(time.DateTime))
		}
		if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			feed.NoteFrom(ip)
		}
		if err := feed.Feed(r.Context(), req.Snapshots); err != nil {
			http.Error(w, "not taken", http.StatusServiceUnavailable)
			return
		}
		out := map[string]any{"device": name, "taken": len(req.Snapshots)}
		if open := s.tvOpen.take(name, time.Now()); len(open) > 0 {
			out["open"] = open // titles a phone sent: the TV opens them
		}
		writeJSONResp(w, out)
	})
}
