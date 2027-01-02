package identify

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// ProviderCatalog is a catalog that knows where titles stream (*TMDB).
type ProviderCatalog interface {
	Providers(ctx context.Context, k Kind, id int) (map[string][]int, error)
}

// AlsoNamedCatalog is a catalog that finds films by the name they have in
// another country (*TMDB).
type AlsoNamedCatalog interface {
	FilmsAlsoNamed(ctx context.Context, q string) ([]Title, error)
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
	{"appletv", []int{350, 2}}, // before Amazon: on a Fire TV it is com.apple.atve.amazon.appletv
	{"amazon", []int{119, 9}},
	{"primevideo", []int{119, 9}},
	{"prime", []int{119, 9}}, // the dashboard's service key
	{"paramount", []int{531, 582}},
	{"crunchyroll", []int{283}},
	{"mubi", []int{11}},
	{"vix", []int{457}},
	{"prendetv", []int{457}}, // ViX's app on a TV, com.univision.prendetv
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

// brands are the names TMDB gives each service. TMDB adds a provider id
// for every new plan ("Amazon Prime Video with Ads" is 2100, "Netflix
// Standard with Ads" 1796), so a fixed list of ids falls behind: a name
// that is the brand alone, or the brand and a plan, is that service.
// Channels sold inside another service ("HBO Max Amazon Channel"), stores
// ("Apple TV Store") and other companies' bundles ("HBO Max on U-Next",
// "Disney+ Hotstar") are not: they are not what you pay for.
var brands = map[string][]string{
	"netflix":     {"netflix"},
	"prime":       {"amazon prime video", "prime video"},
	"hbo":         {"hbo max", "max"},
	"disney":      {"disney plus", "disney+"},
	"appletv":     {"apple tv", "apple tv plus", "apple tv+"},
	"paramount":   {"paramount plus", "paramount+"},
	"crunchyroll": {"crunchyroll"},
	"mubi":        {"mubi"},
	"vix":         {"vix"},
	"pluto":       {"pluto tv"},
	"tubi":        {"tubi", "tubi tv"},
	"peacock":     {"peacock"},
	"hulu":        {"hulu"},
	"starz":       {"starz"},
	"usanetwork":  {"usa network"},
	"nrk":         {"nrk tv", "nrk"},
}

var plans = []string{"", " with ads", " standard with ads", " basic with ads", " premium", " premium plus",
	" plus", " kids", " essential", " with showtime"}

// ServiceOfProvider is the service a TMDB provider name is one of the
// plans of ("prime" for "Amazon Prime Video with Ads"), or "".
func ServiceOfProvider(name string) string {
	n := strings.ToLower(strings.Join(strings.Fields(name), " "))
	for key, names := range brands {
		for _, b := range names {
			for _, p := range plans {
				if n == b+p {
					return key
				}
			}
		}
	}
	return ""
}

// onService finds the one title whose name shares the published title's
// distinctive words and that streams on the app's own service in your
// country. Apps publish localized names TMDB does not list (Disney+ says
// "Looksmaxxing extremo: Asesinato en Pattaya" for Get Huge: Looksmaxxing
// to Death); the words they keep, narrowed to what that service carries
// there, leave one candidate or none.
//
// Your country is a guess (the timezone), and behind a VPN the app shows
// another country's catalog: with nothing on the service here, the one
// title named exactly that on the service anywhere is it. And a brand-new
// title has no provider data at all (HBO Max's "Seized", 2026): among the
// titles named exactly that, the ones known to stream only elsewhere, and
// films shorter than what you already watched, are not it; one left is, or
// the only new one of them (see onlyNew).
//
// A name that only shares a word is taken only when no title is called
// exactly that: Prime's "Bulletproof" is not Bulletproof Monk, whatever your
// country's Prime has.
func (id *Identifier) onService(ctx context.Context, s *model.Session, title string) (*Title, error) {
	pc, ok := id.Catalog.(ProviderCatalog)
	ids := ProvidersOf(s.App.ID)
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
	want := store.NormalizeTitle(foldText(title))
	var here, exactHere, elsewhere, unknown, loose []Title
	namesakes := false
	for _, t := range cands {
		prov, err := pc.Providers(ctx, t.Kind, t.TMDB)
		if err != nil {
			continue
		}
		exact := want != "" && t.Named(want)
		namesakes = namesakes || exact
		switch {
		case hasAny(prov[id.Region], ids):
			here = append(here, t)
			if exact {
				exactHere = append(exactHere, t)
			}
		case !exact:
			// A translated name TMDB does not list, of a show it has no
			// services for yet (new on Disney+): kept when every one of
			// the title's names is in it ("Por la fuerza: ¿Qué le pasó a
			// Todd Stermer?" for "Overkill: What Happened to Todd Stermer?").
			if len(prov) == 0 && t.Kind == Show && len(words) > 0 && sharesAllWords(t, words) {
				loose = append(loose, t)
			}
		case onAny(prov, ids):
			elsewhere = append(elsewhere, t)
		case len(prov) == 0:
			unknown = append(unknown, t)
		}
		// exact, with providers, none of them the app's: not it
	}
	// The name the app published, whole, beats names that only share a
	// word with it ("Seized" over "Contraband: Seized at the Border").
	if len(exactHere) == 1 {
		return &exactHere[0], nil
	}
	if !namesakes && len(here) == 1 {
		return &here[0], nil
	}
	if len(exactHere) > 1 {
		return nil, nil
	}
	if len(elsewhere) > 0 {
		if len(elsewhere) != 1 {
			return nil, nil
		}
		// Another film may have that name only in the country the app shows:
		// 2nd Chance is "Bulletproof" on the British Prime, and the Canadian
		// one has a real Bulletproof. Then there is no telling.
		if ac, ok := id.Catalog.(AlsoNamedCatalog); ok {
			also, err := ac.FilmsAlsoNamed(ctx, title)
			if err != nil {
				return nil, err
			}
			for _, t := range also {
				if t.TMDB == elsewhere[0].TMDB {
					continue
				}
				prov, err := pc.Providers(ctx, Movie, t.TMDB)
				if err != nil {
					return nil, err
				}
				if onAny(prov, ids) {
					return nil, nil
				}
			}
		}
		return &elsewhere[0], nil
	}
	// No provider data: drop the films shorter than what was watched.
	var left []Title
	for _, t := range unknown {
		if t.Kind == Movie && s.Position != nil {
			full, err := id.Catalog.Get(ctx, Movie, t.TMDB)
			if err == nil && full.Runtime > 0 && *s.Position >= time.Duration(full.Runtime+1)*time.Minute {
				continue
			}
		}
		left = append(left, t)
	}
	if len(left) > 1 {
		if t := onlyNew(left, s.StartedAt); t != nil {
			return t, nil
		}
	}
	if len(left) == 0 && len(loose) == 1 {
		return &loose[0], nil // a show: its episode stays a guess you confirm
	}
	if len(left) != 1 {
		return nil, nil
	}
	return &left[0], nil
}

// namesakeOnService is, among the shows called name, the only one on the
// app's service: in your country, else in any, else (a new show TMDB has no
// services for) the only one not known to stream elsewhere. nil when none or
// several are, or when only one show has that name.
func (id *Identifier) namesakeOnService(ctx context.Context, s *model.Session, name string) (*Title, error) {
	pc, ok := id.Catalog.(ProviderCatalog)
	ids := ProvidersOf(s.App.ID)
	if !ok || len(ids) == 0 || id.Region == "" {
		return nil, nil
	}
	shows, err := id.named(ctx, name, Show)
	if err != nil || len(shows) < 2 {
		return nil, err
	}
	var here, anywhere, unknown []*Title
	for _, t := range shows {
		prov, err := pc.Providers(ctx, Show, t.TMDB)
		if err != nil {
			return nil, err // one left out would make another look like the only one
		}
		switch {
		case hasAny(prov[id.Region], ids):
			here = append(here, t)
		case onAny(prov, ids):
			anywhere = append(anywhere, t)
		case len(prov) == 0:
			unknown = append(unknown, t)
		}
	}
	for _, l := range [][]*Title{here, anywhere, unknown} {
		if len(l) == 1 {
			return l[0], nil
		}
		if len(l) > 1 {
			break
		}
	}
	if len(here) == 0 && len(anywhere) == 0 {
		cands := make([]Title, len(unknown))
		for i, t := range unknown {
			cands[i] = *t
		}
		return onlyNew(cands, s.StartedAt), nil
	}
	return nil, nil
}

// newFor is how long after coming out a title may still have no service on
// TMDB while one already shows it: a festival's film reaches its service
// months later (They're Here: Venice in September 2026, HBO Max on 29
// December).
const newFor = 365 * 24 * time.Hour

// onlyNew is, among namesakes TMDB knows no service for in any country, the
// only one that came out in the year before it was played. A service shows
// it and no list says so yet: that is a new title, not an old one nobody
// listed in years nor one still to come. nil when none or several are new,
// or when one has no date to tell by.
func onlyNew(ts []Title, played time.Time) *Title {
	if played.IsZero() {
		played = time.Now()
	}
	var hit *Title
	for i, t := range ts {
		out, err := time.Parse(time.DateOnly, t.Released)
		if err != nil {
			return nil
		}
		if out.After(played.Add(24*time.Hour)) || played.Sub(out) > newFor { // a day: time zones
			continue
		}
		if hit != nil {
			return nil
		}
		hit = &ts[i]
	}
	return hit
}

// nearOnService is for a service that gets the name slightly wrong: Disney+
// publishes the documentary Terror at the Mall (2014) as "Terror in the
// Mall", exactly the name of a 1998 film it has in no country. When film,
// the exact match, is known to stream only elsewhere, and one other film
// with the same name but for small words (in, at, the) is on the app's
// service in some country, that one is it. nil keeps the exact match: what
// TMDB knows of services has gaps.
func (id *Identifier) nearOnService(ctx context.Context, s *model.Session, film Title, title string) (*Title, error) {
	pc, ok := id.Catalog.(ProviderCatalog)
	ids := ProvidersOf(s.App.ID)
	core := coreWords(title)
	if !ok || len(ids) == 0 || !strings.Contains(core, " ") { // one word left says too little
		return nil, nil
	}
	if prov, err := pc.Providers(ctx, Movie, film.TMDB); err != nil || len(prov) == 0 || onAny(prov, ids) {
		return nil, nil
	}
	found, err := id.Catalog.Search(ctx, core)
	if err != nil {
		return nil, err
	}
	var near *Title
	checked := 0
	for i, t := range found {
		if t.Kind != Movie || t.TMDB == film.TMDB || (coreWords(t.Title) != core && coreWords(t.OriginalTitle) != core) {
			continue
		}
		if checked++; checked > 5 {
			break
		}
		prov, err := pc.Providers(ctx, Movie, t.TMDB)
		if err != nil || !onAny(prov, ids) {
			continue
		}
		if near != nil {
			return nil, nil // two of them: no telling
		}
		near = &found[i]
	}
	return near, nil
}

// smallWords join the words of a name and are easily changed for another.
var smallWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the in at on of to and for from by with
		el la los las un una unos unas de del en y e al con por para
		le les l des du et au aux dans sur o os as do da dos das no na nos nas em um uma
		der die das ein eine und im am von zu il lo gli i di della del nel`) {
		m[w] = true
	}
	return m
}()

// coreWords is a name, normalized, without its small words.
func coreWords(name string) string {
	var out []string
	for _, w := range strings.Fields(store.NormalizeTitle(foldText(name))) {
		if !smallWords[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// sharesAllWords: the candidate's name has every one of these words whole.
func sharesAllWords(t Title, words []string) bool {
	for _, w := range words {
		if !sharesTerm(t, w) {
			return false
		}
	}
	return true
}

// onAny: the service carries it in some country.
func onAny(prov map[string][]int, ids []int) bool {
	for _, have := range prov {
		if hasAny(have, ids) {
			return true
		}
	}
	return false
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
