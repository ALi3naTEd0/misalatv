package androidtv

import (
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Fire TV has its own versions of some apps, and a home screen of Amazon's
// that plays trailers by itself.
func TestFireTV(t *testing.T) {
	for pkg, want := range map[string]string{
		"com.amazon.firebat":            "Prime Video",
		"com.amazon.avod":               "Prime Video",
		"com.amazon.firetv.youtube":     "YouTube",
		"com.apple.atve.amazon.appletv": "Apple TV",
		"com.hulu.plus":                 "Hulu",
		"com.amazon.webapps.nbc.syfy":   "Syfy",
		"com.amazon.tv.launcher":        "", // its trailers are nobody's viewing
		"com.amazon.venezia":            "",
		"com.amazon.mp3":                "",
	} {
		for _, front := range []string{pkg, ""} { // over ADB, and from the app on the box
			var o model.Observation
			applySnapshot(Snapshot{Awake: true, Front: front, UptimeMS: 10_000,
				Sessions: []Session{{Package: pkg, State: 3, Position: 1000, Speed: 1, Updated: 9_000, Title: "X"}}}, &o)
			if o.App.Name != want || (want != "") != (o.State == model.StatePlaying) {
				t.Errorf("%s (front %q): %q %s, want %q", pkg, front, o.App.Name, o.State, want)
			}
		}
	}
}
