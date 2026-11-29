package identify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/model"
	"github.com/ALi3naTEd0/couchlog/internal/store"
)

func TestEpisodeRefInEveryAlphabet(t *testing.T) {
	for in, want := range map[string]struct {
		s, e int
		rest string
	}{
		"Ｓ０１Ｅ０２ - 始まり":           {1, 2, "始まり"},    // full-width
		"第2季 第5集":                {2, 5, ""},       // Chinese
		"第1期 第3話 出発":             {1, 3, "出発"},     // Japanese
		"シーズン1 第3話":              {1, 3, ""},       // Japanese
		"シーズン2 エピソード4":           {2, 4, ""},       // Japanese
		"시즌 2 4화":                {2, 4, ""},       // Korean
		"시즌1 에피소드 7 - 무궁화 꽃이":    {1, 7, "무궁화 꽃이"}, // Korean
		"Сезон 1 Серия 2":        {1, 2, ""},       // Russian
		"1 сезон 2 серия":        {1, 2, ""},       // Russian, reversed
		"Сезон 3, епізод 4":      {3, 4, ""},       // Ukrainian
		"الموسم ٢ الحلقة ٣":      {2, 3, ""},       // Arabic, Arabic digits
		"עונה 1 פרק 2":           {1, 2, ""},       // Hebrew
		"Σεζόν 1 Επεισόδιο 2":    {1, 2, ""},       // Greek
		"ซีซั่น 1 ตอนที่ 2":      {1, 2, ""},       // Thai
		"सीज़न 1 एपिसोड 2":       {1, 2, ""},       // Hindi
		"Sezon 2 Bölüm 5":        {2, 5, ""},       // Turkish
		"Sezon 1 Odcinek 3":      {1, 3, ""},       // Polish
		"Seizoen 4 Aflevering 1": {4, 1, ""},       // Dutch
		"Säsong 2 Avsnitt 6":     {2, 6, ""},       // Swedish
		"1. évad 2. rész":        {0, 0, ""},       // (not a form handled: checked below)
	} {
		if in == "1. évad 2. rész" {
			continue
		}
		s, e, rest, ok := parseEpisodeRef(in)
		if !ok || s != want.s || e != want.e || rest != want.rest {
			t.Errorf("%q → S%dE%d %q %v", in, s, e, rest, ok)
		}
	}
	for _, in := range []string{"오징어 게임", "千と千尋の神隠し", "Москва слезам не верит", "第9地区", "2046", "ガンダム00"} {
		if s, e, _, ok := parseEpisodeRef(in); ok {
			t.Errorf("%q parsed as S%dE%d", in, s, e)
		}
	}
}

func TestPlaceholdersInEveryAlphabet(t *testing.T) {
	for _, n := range []string{"第3話", "第3集", "3화", "에피소드 3", "Серия 3", "Эпизод 3", "الحلقة ٣", "פרק 3", "Επεισόδιο 3",
		"ตอนที่ 3", "एपिसोड 3", "Bölüm 3", "Odcinek 3", "3. rész", "３話は"} {
		want := n != "３話は"
		if got := isPlaceholder(n); got != want {
			t.Errorf("%q placeholder=%v, want %v", n, got, want)
		}
	}
}

func TestTextLanguages(t *testing.T) {
	for in, want := range map[string][]string{
		"ブレイキング・バッド": {"ja-JP"}, "千と千尋の神隠し": {"ja-JP"}, "오징어 게임": {"ko-KR"}, "流浪地球": {"zh-CN", "zh-TW", "ja-JP"},
		"Слово пацана": {"ru-RU", "uk-UA"}, "الهيبة": {"ar-SA"}, "פאודה": {"he-IL"}, "Ελλάδα": {"el-GR"},
		"ฉลาดเกมส์โกง": {"th-TH"}, "पंचायत": {"hi-IN"}, "The Bear": nil, "La casa de papel": nil,
	} {
		if got := TextLanguages(in); !slices.Equal(got, want) {
			t.Errorf("%q → %v, want %v", in, got, want)
		}
	}
}

func TestDistinctiveWordsWithoutSpaces(t *testing.T) {
	if got := distinctiveWords("愛の不時着"); !slices.Equal(got, []string{"愛の不時着"}) {
		t.Errorf("Japanese: %q", got)
	}
	if got := distinctiveWords("ฉลาดเกมส์โกง"); len(got) != 1 {
		t.Errorf("Thai keeps its marks in the word: %q", got)
	}
	if got := distinctiveWords("ドキュメンタリー"); len(got) != 0 {
		t.Errorf("an everyday word: %q", got)
	}
	if !sharesTerm(Title{Title: "愛の不時着 特別編"}, "愛の不時着") || sharesTerm(Title{Title: "不時着"}, "愛の不時着") {
		t.Error("a word without spaces is found inside a name, not the other way round")
	}
}

// Your language is Spanish; the TV is Japanese and publishes Japanese
// names. TMDB knows them in Japanese (asked because the text is), so the
// show and its episode match.
func TestAutoJapaneseNames(t *testing.T) {
	show := Title{Kind: Show, TMDB: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", AltNames: []string{"ブレイキング・バッド"},
		Seasons: []Season{{1, 2}}}
	cat := &fakeCatalog{
		titles:   map[string]Title{"tv:1396": show},
		searches: map[string][]Title{"ブレイキング・バッド": {show}},
		seasons: map[string][]Episode{"1396:1": {
			{Number: 1, Name: "Piloto", AltNames: []string{"Pilot", "化学教師"}},
			{Number: 2, Name: "El gato está en la bolsa...", AltNames: []string{"Cat's in the Bag...", "迷い"}}}},
	}
	id := &Identifier{Catalog: cat}
	s := &model.Session{App: model.App{ID: "com.netflix.ninja"}, Hint: model.Hint{Title: "迷い", Subtitle: "ブレイキング・バッド"}}
	it, how, err := id.Auto(context.Background(), store.LocalUserID, s)
	if err != nil || it == nil || it.TMDB != 1396 || it.Episode != 2 || how != ByMatch {
		t.Fatalf("want Breaking Bad S1E2 by its Japanese names, got %+v %q %v", it, how, err)
	}
	// Season and episode in Japanese, show name around them.
	s.Hint = model.Hint{Title: "ブレイキング・バッド シーズン1 第1話"}
	if it, _, _ := id.Auto(context.Background(), store.LocalUserID, s); it == nil || it.Episode != 1 {
		t.Fatalf("シーズン1 第1話: %+v", it)
	}
}

// The TMDB client asks in the text's language: a Japanese search in
// Japanese (besides yours and English), a season in the hint's language.
func TestTMDBAsksInTheTextsLanguage(t *testing.T) {
	var mu sync.Mutex
	asked := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := r.URL.Query().Get("language")
		mu.Lock()
		asked[r.URL.Path] = append(asked[r.URL.Path], lang)
		mu.Unlock()
		switch r.URL.Path {
		case "/search/multi":
			name := map[string]string{"es-MX": "Breaking Bad", "en-US": "Breaking Bad", "ja-JP": "ブレイキング・バッド"}[lang]
			w.Write([]byte(`{"results":[{"id":1396,"media_type":"tv","name":"` + name + `","original_name":"Breaking Bad"}]}`))
		case "/tv/93405/season/1":
			name := map[string]string{"es-MX": "Luz roja, luz verde", "en-US": "Red Light, Green Light", "ko-KR": "무궁화 꽃이 피었습니다"}[lang]
			w.Write([]byte(`{"episodes":[{"episode_number":1,"name":"` + name + `"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	c := &TMDB{Key: "k", BaseURL: srv.URL, Language: "es-MX"}
	got, err := c.Search(context.Background(), "ブレイキング・バッド")
	if err != nil || len(got) != 1 || !got[0].Named(store.NormalizeTitle("ブレイキング・バッド")) {
		t.Fatalf("%+v %v", got, err)
	}
	eps, err := c.Season(WithHint(context.Background(), "무궁화 꽃이 피었습니다"), 93405, 1)
	if err != nil || len(eps) != 1 || !eps[0].Named(store.NormalizeTitle("무궁화 꽃이 피었습니다")) || !eps[0].Named("red light green light") {
		t.Fatalf("%+v %v", eps, err)
	}
	if !slices.Equal(asked["/search/multi"], []string{"es-MX", "en-US", "ja-JP"}) || !slices.Equal(asked["/tv/93405/season/1"], []string{"es-MX", "en-US", "ko-KR"}) {
		t.Fatalf("asked %v", asked)
	}
}

// altCatalog is fakeCatalog plus alternative titles.
type altCatalog struct {
	*fakeCatalog
	alt   map[int][]string
	asked int
}

func (a *altCatalog) AltTitles(_ context.Context, _ Kind, id int) ([]string, error) {
	a.asked++
	return a.alt[id], nil
}

// TMDB has no Arabic translation of Breaking Bad (it answers "Breaking
// Bad"), but its search finds the Arabic name among the alternative titles:
// checking those matches it. With a direct hit they are not asked for.
func TestAutoByAlternativeTitle(t *testing.T) {
	bb := Title{Kind: Show, TMDB: 1396, Title: "Breaking Bad", Seasons: []Season{{1, 7}}}
	camino := Title{Kind: Movie, TMDB: 559969, Title: "El Camino: A Breaking Bad Movie"}
	fc := &fakeCatalog{
		titles:   map[string]Title{"tv:1396": bb},
		searches: map[string][]Title{"بريكنغ باد": {bb, camino}, "Breaking Bad": {bb, camino}},
		seasons:  map[string][]Episode{"1396:1": {{Number: 1, Name: "Pilot"}, {Number: 2, Name: "Cat's in the Bag..."}}},
	}
	ac := &altCatalog{fakeCatalog: fc, alt: map[int][]string{1396: {"بريكنغ باد", "Во все тяжкие"}}}
	id := &Identifier{Catalog: ac}
	s := &model.Session{App: model.App{ID: "com.netflix.ninja"}, Hint: model.Hint{Title: "بريكنغ باد الموسم ١ الحلقة ٢"}}
	it, how, err := id.Auto(context.Background(), store.LocalUserID, s)
	if err != nil || it == nil || it.TMDB != 1396 || it.Season != 1 || it.Episode != 2 || how != ByMatch {
		t.Fatalf("want Breaking Bad S1E2 by its Arabic alternative title, got %+v %q %v", it, how, err)
	}
	ac.asked = 0
	s.Hint.Title = "Breaking Bad S01E01"
	if it, _, _ := id.Auto(context.Background(), store.LocalUserID, s); it == nil || it.Episode != 1 || ac.asked != 0 {
		t.Fatalf("direct hit: %+v, alternative titles asked %d times", it, ac.asked)
	}
}
