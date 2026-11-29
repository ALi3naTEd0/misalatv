package store

import "testing"

func TestNormalizeTitleAnyAlphabet(t *testing.T) {
	same := [][2]string{
		{"Les Enfants vont bien!", "les enfants vont bien"},
		{"Laurie & Jessie", "Laurie and Jessie"},
		{"Ｓ０１Ｅ０２ ＴＥＳＴ", "s01e02 test"}, // full-width
		{"الحلقة ٣", "الحلقة 3"},       // Arabic-Indic digits
		{"भाग ३", "भाग 3"},             // Devanagari digits
		{"Ελλάδα", "ελλαδα"},           // Greek accents and case
		{"Ёлки", "елки"},               // ё is е
		{"ブレイキング・バッド", "ブレイキング バッド"},
		{"Привет, мир!", "привет мир"},
	}
	for _, p := range same {
		if a, b := NormalizeTitle(p[0]), NormalizeTitle(p[1]); a != b {
			t.Errorf("%q → %q, %q → %q: want the same", p[0], a, p[1], b)
		}
	}
	differ := [][2]string{
		{"ガンダム", "カンダム"},   // the voicing mark is a different letter
		{"Война", "Воина"}, // й is not и
		{"ซีซั่น", "ซซน"},  // Thai vowels stay
		{"नमस्ते", "नमसत"}, // Devanagari vowel signs stay
		{"오징어 게임", "오징어"},
	}
	for _, p := range differ {
		if a, b := NormalizeTitle(p[0]), NormalizeTitle(p[1]); a == b {
			t.Errorf("%q and %q both → %q: want them different", p[0], p[1], a)
		}
	}
	if got := NormalizeTitle("ガンダム"); got != "ガンダム" {
		t.Errorf("Japanese comes back composed: %q", got)
	}
}
