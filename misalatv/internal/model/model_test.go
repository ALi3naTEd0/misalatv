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
