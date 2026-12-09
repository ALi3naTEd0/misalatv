package model

import "testing"

// A hint that grows (people or the episode arrive after the title) is a new
// key, so it is identified again.
func TestHintKeyGrows(t *testing.T) {
	h := Hint{Title: "Amor, romance y chocolate (2019)"}
	k := h.Key()
	h.People = []string{"Jonathan Wright", "Lacey Chabert"}
	if h.Key() == k {
		t.Fatal("people arriving did not change the key")
	}
	k = h.Key()
	h.Season, h.Episode = 1, 2
	if h.Key() == k {
		t.Fatal("the episode arriving did not change the key")
	}
	if (Hint{Title: "a", Subtitle: "b"}).Key() == (Hint{Title: "a\x00b"}).Key() {
		t.Fatal("different hints share a key")
	}
}

func TestEpisodeName(t *testing.T) {
	for in, want := range map[string]string{
		"S1:E1 Like a House on Fire": "Like a House on Fire",
		"S02E10 - The End":           "The End",
		"Like a House on Fire":       "Like a House on Fire",
		"S1:E1":                      "S1:E1",
		"Season of the Witch":        "Season of the Witch",
	} {
		if got := EpisodeName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
