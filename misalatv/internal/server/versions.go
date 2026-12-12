package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
)

// appVersionHeader is the version a linked TV or phone app says it is, with
// each request; the browser extension says it in its reports.
const appVersionHeader = "X-MiSalaTV-App"

var reAppVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,59}$`)

// loadVersions reads versions.json once; s.mu is held.
func (s *Server) loadVersions() {
	if s.versions != nil {
		return
	}
	s.versions = map[int64]string{}
	if s.DataDir == "" {
		return
	}
	if b, err := os.ReadFile(filepath.Join(s.DataDir, "versions.json")); err == nil {
		_ = json.Unmarshal(b, &s.versions)
		if s.versions == nil { // "null"
			s.versions = map[int64]string{}
		}
	}
}

// versionOf is the app's version on a device, "" until it says it.
func (s *Server) versionOf(id int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadVersions()
	return s.versions[id]
}

// setVersion keeps the version the app on a device says it is, for About.
func (s *Server) setVersion(id int64, v string) {
	if id == 0 || !reAppVersion.MatchString(v) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadVersions()
	if s.versions[id] == v {
		return
	}
	s.versions[id] = v
	if s.DataDir != "" {
		b, _ := json.MarshalIndent(s.versions, "", " ")
		_ = os.WriteFile(filepath.Join(s.DataDir, "versions.json"), b, 0o600)
	}
}

// noteAppVersion keeps the version of the linked app named after its device.
func (s *Server) noteAppVersion(device, v string) {
	if v == "" {
		return
	}
	for _, t := range s.deviceTrackers() {
		if t.name == device {
			s.setVersion(t.id, v)
			return
		}
	}
}
