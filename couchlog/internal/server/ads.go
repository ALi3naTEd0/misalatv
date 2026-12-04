package server

import (
	"context"
	"errors"

	"github.com/ALi3naTEd0/couchlog/internal/api"
	"github.com/ALi3naTEd0/couchlog/internal/blocker"
	"github.com/ALi3naTEd0/couchlog/internal/config"
	"github.com/ALi3naTEd0/couchlog/internal/smarttube"
)

func adsConfig(a *config.Ads) blocker.Config {
	if a == nil {
		return blocker.Config{}
	}
	return blocker.Config{Enabled: a.Enabled, Listen: a.Listen, Upstream: a.Upstream,
		Services: a.Services, Extra: a.Extra, Allow: a.Allow, Keep: true}
}

// adContext tells the blocker which device and app a client address is, so a
// blocked query is credited to what is playing.
func (s *Server) adContext(ip string) (device, app string) {
	for _, d := range s.deviceTrackers() {
		if d.host == ip {
			o, _ := d.tr.Last()
			return d.name, o.App.ID
		}
	}
	return "", ""
}

// SaveAds writes the switches back to the settings file, when there is one.
// Everything else in [ads] (listen, upstream, extra, allow) is left alone.
func (s *Server) SaveAds(c blocker.Config) error {
	s.mu.Lock()
	if s.Config.Ads == nil {
		s.Config.Ads = &config.Ads{}
	}
	a := s.Config.Ads
	a.Enabled, a.Services = c.Enabled, c.Services
	cfg, path := *s.Config, s.ConfigPath
	s.mu.Unlock()
	if path == "" {
		return nil
	}
	return cfg.Save(path)
}

// adBox finds an Android TV by its database id, for the SmartTube actions.
func (s *Server) adBox(id int64) (host, keyFile string, ok bool) {
	for _, d := range s.deviceTrackers() {
		if d.id == id && d.kind == "androidtv" {
			return d.host, d.keyFile, true
		}
	}
	return "", "", false
}

// AdBoxes lists the Android TV boxes, with what they are doing now, so the
// Ads screen can offer SmartTube on each.
func (s *Server) AdBoxes() []api.AdBox {
	states := s.DeviceStates()
	out := []api.AdBox{}
	for _, d := range s.deviceTrackers() {
		if d.kind != "androidtv" {
			continue
		}
		st := states[d.id]
		out = append(out, api.AdBox{ID: d.id, Name: d.name, State: st.State, Model: st.Model})
	}
	return out
}

// SmartTubeStatus asks a box what it has and GitHub what the latest release
// is. It is a fresh ADB connection, not the playback listener's.
func (s *Server) SmartTubeStatus(ctx context.Context, id int64) (smarttube.Status, error) {
	host, key, ok := s.adBox(id)
	if !ok {
		return smarttube.Status{}, errors.New("that device is not an Android TV")
	}
	return smarttube.Check(ctx, host, key), nil
}

// SmartTubeInstall downloads and installs SmartTube on a box. Only one
// install per box at a time.
func (s *Server) SmartTubeInstall(ctx context.Context, id int64) (smarttube.Status, error) {
	host, key, ok := s.adBox(id)
	if !ok {
		return smarttube.Status{}, errors.New("that device is not an Android TV")
	}
	s.stMu.Lock()
	if s.stBusy == nil {
		s.stBusy = map[int64]bool{}
	}
	if s.stBusy[id] {
		s.stMu.Unlock()
		return smarttube.Status{}, errors.New("an install is already running on that box")
	}
	s.stBusy[id] = true
	s.stMu.Unlock()
	defer func() {
		s.stMu.Lock()
		delete(s.stBusy, id)
		s.stMu.Unlock()
	}()
	return smarttube.Install(ctx, host, key)
}
