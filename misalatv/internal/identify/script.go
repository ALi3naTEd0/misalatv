package identify

import (
	"context"
	"unicode"
)

// TextLanguages are the TMDB languages to ask for names in, from the
// alphabet a text is written in: Japanese for kana, Korean for Hangul,
// Chinese (and Japanese) for Han alone, Russian and Ukrainian for Cyrillic,
// and one language each for Arabic, Hebrew, Greek, Thai and Devanagari.
// Latin text gives none: your language and English cover it.
func TextLanguages(s string) []string {
	n := map[*unicode.RangeTable]int{}
	scripts := []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Han, unicode.Cyrillic,
		unicode.Arabic, unicode.Hebrew, unicode.Greek, unicode.Thai, unicode.Devanagari}
	for _, r := range s {
		for _, sc := range scripts {
			if unicode.Is(sc, r) {
				n[sc]++
				break
			}
		}
	}
	switch {
	case n[unicode.Hiragana]+n[unicode.Katakana] > 0:
		return []string{"ja-JP"}
	case n[unicode.Hangul] > 0:
		return []string{"ko-KR"}
	case n[unicode.Han] > 0:
		return []string{"zh-CN", "zh-TW", "ja-JP"}
	case n[unicode.Cyrillic] > 0:
		return []string{"ru-RU", "uk-UA"}
	case n[unicode.Arabic] > 0:
		return []string{"ar-SA"}
	case n[unicode.Hebrew] > 0:
		return []string{"he-IL"}
	case n[unicode.Greek] > 0:
		return []string{"el-GR"}
	case n[unicode.Thai] > 0:
		return []string{"th-TH"}
	case n[unicode.Devanagari] > 0:
		return []string{"hi-IN"}
	}
	return nil
}

type hintKey struct{}

// WithHint tells the catalog what text is being matched, so a season's
// episode names are also asked in that text's language (a Korean episode
// name for a Korean title, whatever your language is).
func WithHint(ctx context.Context, text string) context.Context {
	if l := TextLanguages(text); len(l) > 0 {
		return context.WithValue(ctx, hintKey{}, l)
	}
	return ctx
}

// HintLanguages are the languages WithHint set; none outside Auto.
func HintLanguages(ctx context.Context) []string {
	l, _ := ctx.Value(hintKey{}).([]string)
	return l
}
