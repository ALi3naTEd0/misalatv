package api

import "testing"

// Apple TV's app on a Fire TV has "amazon" in its name and is not Prime.
func TestFireTVServices(t *testing.T) {
	for id, want := range map[string]string{"com.apple.atve.amazon.appletv": "appletv", "com.amazon.firebat": "prime",
		"com.amazon.firetv.youtube": "youtube", "com.hulu.plus": "hulu", "amazon": "prime"} {
		if got := ServiceOf(id, "").Key; got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
}
