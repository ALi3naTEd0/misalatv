package api

import "testing"

// Plezy plays your Plex library: its hours are Plex's, and nothing asks for
// its price.
func TestPlezyIsPlex(t *testing.T) {
	if got := ServiceOf("com.edde746.plezy", "Plezy"); got.Key != "plex" || got.Free != "library" {
		t.Errorf("%+v", got)
	}
}
