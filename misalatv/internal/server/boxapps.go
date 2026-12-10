package server

import (
	"net"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/jellyfin"
	"github.com/ALi3naTEd0/misalatv/internal/source/kodi"
)

// Kodi, Emby and Jellyfin are apps, not devices. When one plays on the box,
// the box keeps the session (it is where you watch) and the app's own
// source, which MiSalaTV follows by its server or web interface, only adds
// what it knows for sure: the exact title, its ids, its file. Played
// anywhere else (a phone, a browser, a Kodi on another computer) the app's
// source records it itself.

// boxApps are the box apps whose plays an app source also reports.
var boxApps = map[string]model.App{
	"org.xbmc.kodi":          kodi.App,
	"tv.emby.embyatv":        jellyfin.EmbyApp,
	"org.jellyfin.androidtv": jellyfin.App,
}

// appKinds are the device kinds of those sources, by their app.
var appKinds = map[string]string{kodi.App.ID: "kodi", jellyfin.EmbyApp.ID: "emby", jellyfin.App.ID: "jellyfin"}

// fresh is how long an app source's last play is taken as now.
const fresh = 15 * time.Second

// follows says whether an app source for app is set up.
func (s *Server) follows(app string) bool {
	kind := appKinds[app]
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		if d.Kind == kind {
			return true
		}
	}
	return false
}

// fromApp gives a box observation of Kodi, Emby or Jellyfin what that app's
// source reports now: the box tells that you watch, the app what.
func (s *Server) fromApp(o model.Observation) model.Observation {
	app, ok := boxApps[o.App.ID]
	if !ok || !s.follows(app.ID) {
		return o
	}
	o.App = app // always: a session does not change app midway
	s.jf.mu.Lock()
	l, seen := s.jf.last[app.ID]
	s.jf.mu.Unlock()
	if !seen || time.Since(l.At) > fresh || (l.State != model.StatePlaying && l.State != model.StatePaused) {
		return o
	}
	o.MediaID, o.Hint = l.MediaID, l.Hint
	if l.Position != nil {
		o.Position, o.Duration = l.Position, l.Duration
	}
	if l.Video != nil {
		o.Video = l.Video
	}
	return o
}

// toBox keeps an app source's play for the box when it plays there; the
// source then reports nothing of its own (idle), so no second session.
func (s *Server) toBox(o model.Observation, host string) model.Observation {
	if o.State == model.StatePlaying || o.State == model.StatePaused {
		s.jf.mu.Lock()
		if s.jf.last == nil {
			s.jf.last = map[string]model.Observation{}
		}
		s.jf.last[o.App.ID] = o
		s.jf.mu.Unlock()
	}
	if o.State == model.StateIdle || o.State == model.StateOff || !s.onBox(o.App.ID, host) {
		return o
	}
	return model.Observation{DeviceID: o.DeviceID, At: o.At, State: model.StateIdle, App: o.App}
}

// onBox says whether app plays on a box MiSalaTV reads: a Kodi at a box's
// address always does; Emby or Jellyfin when a box has its app open.
func (s *Server) onBox(app, host string) bool {
	s.mu.Lock()
	trs := append([]deviceTracker(nil), s.trackers...)
	s.mu.Unlock()
	for _, d := range trs {
		if d.kind != "androidtv" {
			continue
		}
		if app == kodi.App.ID && host != "" && d.host == host {
			return true
		}
		if l, _ := d.tr.Last(); l.App.ID == app && time.Since(l.At) < time.Minute {
			return true
		}
	}
	return false
}

// hostOf is host's address without its port.
func hostOf(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
