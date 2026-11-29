package identify

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/ALi3naTEd0/couchlog/internal/store"
)

// ProviderCatalog is a catalog that knows where titles stream (*TMDB).
type ProviderCatalog interface {
	Providers(ctx context.Context, k Kind, id int) (map[string][]int, error)
}

// providerIDs are TMDB's watch-provider ids for the apps' services; one
// app may count as several (HBO Max was Max for a while).
var providerIDs = []struct {
	match string
	ids   []int
}{
	{"netflix", []int{8, 1796}},
	{"disney", []int{337}},
	{"wbd", []int{1899, 384}}, // HBO Max (com.wbd.stream), Max
	{"hbo", []int{1899, 384}},
	{"amazon", []int{119, 9}},
	{"primevideo", []int{119, 9}},
	{"appletv", []int{350, 2}},
	{"paramount", []int{531, 582}},
	{"crunchyroll", []int{283}},
	{"mubi", []int{11}},
	{"vix", []int{457}},
	{"pluto", []int{300}},
	{"tubi", []int{73}},
	{"peacock", []int{386, 387}},
	{"hulu", []int{15}},
	{"starz", []int{43}},
}

// ProvidersOf returns the TMDB provider ids for an app, or nil.
func ProvidersOf(appID string) []int {
	a := strings.ToLower(appID)
	for _, p := range providerIDs {
		if strings.Contains(a, p.match) {
			return p.ids
		}
	}
	return nil
}

// onService finds the one title whose name shares the published title's
// distinctive words and that streams on the app's own service in your
// country. Apps publish localized names TMDB does not list (Disney+ says
// "Looksmaxxing extremo: Asesinato en Pattaya" for Get Huge: Looksmaxxing
// to Death); the words they keep, narrowed to what that service carries
// there, leave one candidate or none.
func (id *Identifier) onService(ctx context.Context, appID, title string) (*Title, error) {
	pc, ok := id.Catalog.(ProviderCatalog)
	ids := ProvidersOf(appID)
	if !ok || len(ids) == 0 || id.Region == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var cands []Title
	words := distinctiveWords(title)
	for _, q := range searchTerms(title) {
		found, err := id.Catalog.Search(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, t := range found {
			key := fmt.Sprintf("%s:%d", t.Kind, t.TMDB)
			// The name holds what was searched, or (a translated title:
			// "El escándalo de Randall Emmet" for "The Randall Scandal")
			// one of the title's distinctive words.
			if seen[key] || !(sharesTerm(t, q) || sharesAnyWord(t, words)) {
				continue
			}
			seen[key] = true
			cands = append(cands, t)
		}
	}
	if len(cands) > 20 {
		cands = cands[:20] // a word that common narrows nothing; keep the calls bounded
	}
	var hits []Title
	for _, t := range cands {
		prov, err := pc.Providers(ctx, t.Kind, t.TMDB)
		if err != nil {
			continue
		}
		if hasAny(prov[id.Region], ids) {
			hits = append(hits, t)
		}
	}
	if len(hits) != 1 {
		return nil, nil
	}
	return &hits[0], nil
}

// searchTerms are what to search for: the whole title, its parts around
// ":" and " - ", and its distinctive words (long, not everyday ones).
func searchTerms(title string) []string {
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		for _, x := range out {
			if strings.EqualFold(x, s) {
				return
			}
		}
		out = append(out, s)
	}
	title = foldText(title) // "：" is ":"
	add(title)
	for _, sep := range []string{":", " - ", " – ", " | "} {
		if strings.Contains(title, sep) {
			for _, p := range strings.Split(title, sep) {
				add(p)
			}
		}
	}
	for _, w := range distinctiveWords(title) {
		add(w)
	}
	return out
}

// distinctiveWords are a title's long words that are not everyday ones:
// names, mostly, which translations keep. A word's marks (Thai and
// Devanagari vowels, accents) are part of it. Chinese, Japanese, Korean and
// Thai pack more into a letter: three make a word long, elsewhere seven.
func distinctiveWords(title string) []string {
	var out []string
	inWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc)
	}
	for _, w := range strings.FieldsFunc(foldText(title), func(r rune) bool { return !inWord(r) }) {
		letters, dense := 0, false
		for _, r := range w {
			if unicode.IsLetter(r) {
				letters++
			}
			dense = dense || denseScript(r)
		}
		long := letters >= 7 || (dense && letters >= 3)
		if long && !commonWord[strings.ToLower(w)] {
			out = append(out, w)
		}
	}
	return out
}

// denseScript: a letter of an alphabet where a word is a few letters, often
// written without spaces (Chinese, Japanese, Korean, Thai).
func denseScript(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai)
}

// sharesAnyWord: the candidate's name has one of these words whole.
func sharesAnyWord(t Title, words []string) bool {
	for _, w := range words {
		if sharesTerm(t, w) {
			return true
		}
	}
	return false
}

// sharesTerm: the candidate's name really contains the searched words
// (TMDB's search is loose).
// Written without spaces (Chinese, Japanese, Thai), a word is found inside
// the name; elsewhere it must be a whole word.
func sharesTerm(t Title, q string) bool {
	nq := store.NormalizeTitle(q)
	if nq == "" {
		return false
	}
	nospace := strings.IndexFunc(nq, denseScript) >= 0
	for _, n := range t.names() {
		nn := store.NormalizeTitle(n)
		if nospace && strings.Contains(nn, nq) || strings.Contains(" "+nn+" ", " "+nq+" ") {
			return true
		}
	}
	return false
}

func hasAny(have, want []int) bool {
	for _, h := range have {
		for _, w := range want {
			if h == w {
				return true
			}
		}
	}
	return false
}

// commonWord: long words that name nothing on their own.
var commonWord = map[string]bool{
	"episode": true, "episodio": true, "capitulo": true, "capítulo": true, "temporada": true, "season": true,
	"asesinato": true, "asesinatos": true, "documental": true, "documentary": true,
	"extremo": true, "extreme": true, "historia": true, "history": true, "special": true, "especial": true,
	"película": true, "pelicula": true, "original": true, "version": true, "versión": true, "trailer": true,
	"misterio": true, "mystery": true, "secretos": true, "secrets": true, "nacional": true, "national": true,
	// Portuguese, French, German, Italian
	"episódio": true, "épisode": true, "capitolo": true, "chapitre": true, "stagione": true, "staffel": true,
	"documentário": true, "documentaire": true, "documentario": true, "dokumentation": true,
	"história": true, "histoire": true, "geschichte": true, "storia": true, "spécial": true, "speciale": true,
	"mistério": true, "mystère": true, "segredos": true, "geheimnisse": true, "segreti": true,
	"assassinato": true, "assassinat": true, "omicidio": true, "versão": true, "versione": true,
	"originale": true, "nazionale": true, "nationale": true,
	// other alphabets: documentary, series, film, season, episode, special
	"ドキュメンタリー": true, "シリーズ": true, "スペシャル": true, "纪录片": true, "紀錄片": true, "電視劇": true, "电视剧": true,
	"다큐멘터리": true, "스페셜": true, "документальный": true, "документальная": true, "сериал": true, "специальный": true,
	"الوثائقي": true, "وثائقي": true, "المسلسل": true, "الموسم": true, "الحلقة": true, "ντοκιμαντέρ": true, "επεισόδιο": true,
	"สารคดี": true, "ซีซั่น": true, "डॉक्यूमेंट्री": true,
}
