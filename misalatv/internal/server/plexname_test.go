package server

import "testing"

// A Plex player on a box MiSalaTV reads takes the box's name.
func TestBoxNamed(t *testing.T) {
	s := &Server{}
	s.trackers = []deviceTracker{
		{kind: "androidtv", host: "192.168.1.249:5555", name: "Android TV"},
		{kind: "tvapp", host: "192.168.1.220", name: "Bedroom TV"},
	}
	for addr, want := range map[string]string{"192.168.1.249": "Android TV", "192.168.1.220": "", "10.0.0.5": "", "": ""} {
		if got := s.boxNamed(addr); got != want {
			t.Errorf("boxNamed(%q) = %q, want %q", addr, got, want)
		}
	}
}
