package identify

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestParseEpisodeRef(t *testing.T) {
	for in, want := range map[string]struct {
		s, e int
		rest string
	}{
		"S02:E21 - Lauren":        {2, 21, "Lauren"},
		"S1 E2":                   {1, 2, ""},
		"Ozark S01E02":            {1, 2, "Ozark"},
		"T1:E2 La caída":          {1, 2, "La caída"},
		"Season 1: Episode 2":     {1, 2, ""},
		"Temporada 3 Episodio 10": {3, 10, ""},
		"1x02 - Pilot":            {1, 2, "Pilot"},
		"Season 2, Ep. 4 · Heist": {2, 4, "Heist"},
		"Temporada 2 Episódio 3":  {2, 3, ""}, // Portuguese
		"Saison 1 Épisode 4":      {1, 4, ""}, // French
		"S1 É5 - Le départ":       {1, 5, "Le départ"},
		"Staffel 3 Folge 7":       {3, 7, ""}, // German
		"Stagione 2 Episodio 1":   {2, 1, ""}, // Italian
	} {
		s, e, rest, ok := parseEpisodeRef(in)
		if !ok || s != want.s || e != want.e || rest != want.rest {
			t.Errorf("%q → S%dE%d %q %v", in, s, e, rest, ok)
		}
	}
	for _, in := range []string{"The Rise of Top G", "Polyester King", "RESUMEN: PSG 2-2 AS ROMA", "Studio 54"} {
		if _, _, _, ok := parseEpisodeRef(in); ok {
			t.Errorf("%q parsed as an episode", in)
		}
	}
}

// autoCatalog holds the shows from your real sessions.
func autoCatalog() *fakeCatalog {
	c := catalog()
	unseamly := Title{Kind: Show, TMDB: 300100, Title: "Unseamly: The Investigation of Peter Nygård", Seasons: []Season{{Number: 1, Episodes: 4}}}
	short := Title{Kind: Show, TMDB: 300101, Title: "Unseamly: The Investigation of Pete", Seasons: []Season{{Number: 1, Episodes: 4}}}
	tate := Title{Kind: Show, TMDB: 343245, Title: "Andrew Tate: Toxic Empire", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 4}}}
	intervention := Title{Kind: Show, TMDB: 1435, Title: "Intervention", Seasons: []Season{{Number: 1, Episodes: 12}, {Number: 2, Episodes: 26}, {Number: 3, Episodes: 15}}}
	fire := Title{Kind: Movie, TMDB: 555, Title: "Missing from Fire Trail Road", Year: 2025}
	for _, x := range []Title{unseamly, short, tate, intervention, fire} {
		c.titles[string(x.Kind)+":"+itoa(x.TMDB)] = x
	}
	c.seasons["300101:1"] = []Episode{{Number: 1, Name: "Polyester King"}, {Number: 2, Name: "Devil in His Eyes"}}
	c.seasons["343245:1"] = []Episode{{Number: 1, Name: "Episode 1"}, {Number: 2, Name: "Episode 2"}}
	c.seasons["1435:2"] = []Episode{{Number: 20, Name: "Laurie & Jessie"}, {Number: 21, Name: "Lauren"}, {Number: 22, Name: "Ryan"}}
	// as TMDB lists it: Tubi calls "Kim" S3E2
	c.seasons["1435:3"] = []Episode{{Number: 1, Name: "Ryan"}, {Number: 2, Name: "Jacob"}, {Number: 3, Name: "Kim"}}
	c.searches["Unseamly: The Investigation of Pete"] = []Title{short}
	c.searches["Andrew Tate: Toxic Empire"] = []Title{tate}
	c.searches["Missing From Fire Trail Road"] = []Title{fire}
	return c
}

func itoa(n int) string { return strconv.Itoa(n) }

func autoRig(t *testing.T) (*Identifier, *store.Store) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Identifier{Catalog: autoCatalog(), Aliases: st, History: st}, st
}

func hbo(title, sub string) *model.Session {
	return &model.Session{App: model.App{ID: "com.wbd.stream"}, Hint: model.Hint{Title: title, Subtitle: sub}}
}

func TestAutoHBOEpisodeByName(t *testing.T) {
	id, _ := autoRig(t)
	it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo("Devil in His Eyes", "Unseamly: The Investigation of Pete"))
	if err != nil || it == nil || it.TMDB != 300101 || it.Season != 1 || it.Episode != 2 || how != ByMatch {
		t.Fatalf("%+v %q %v", it, how, err)
	}
}

func TestAutoNewSeriesGuessesNextEpisode(t *testing.T) {
	id, st := autoRig(t)
	ctx := context.Background()
	it, how, err := id.Auto(ctx, store.LocalUserID, hbo("The Rise of Top G", "Andrew Tate: Toxic Empire"))
	if err != nil || it == nil || it.Episode != 1 || how != ByProgress || !how.Guessed() {
		t.Fatalf("first: %+v %q %v", it, how, err)
	}
	// After E1 is in the history, the next unnamed episode is E2.
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream"}, "", time.Now())
	st.Identify(ctx, sess.ID, []model.Item{*it}, nil, time.Now())
	it, how, _ = id.Auto(ctx, store.LocalUserID, hbo("Episode Two Name", "Andrew Tate: Toxic Empire"))
	if it == nil || it.Episode != 2 || how != ByProgress {
		t.Errorf("second: %+v %q", it, how)
	}
	// TMDB lists two episodes so far; after E2 the guess goes on to E3 anyway.
	sess2, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream"}, "", time.Now().Add(time.Minute))
	st.Identify(ctx, sess2.ID, []model.Item{*it}, nil, time.Now())
	it, how, _ = id.Auto(ctx, store.LocalUserID, hbo("Third", "Andrew Tate: Toxic Empire"))
	if it == nil || it.Season != 1 || it.Episode != 3 || how != ByProgress {
		t.Errorf("beyond what TMDB lists: %+v %q", it, how)
	}
}

// The app's name for the episode may be a translation no one lists: the one
// after your last, a guess, unless its length says it is another.
func TestAutoNamedEpisodesButNoMatchGuesses(t *testing.T) {
	id, _ := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	c.seasons["300101:1"][0].Runtime = 50
	ctx := context.Background()
	s := hbo("Some Other Name", "Unseamly: The Investigation of Pete")
	if it, how, err := id.Auto(ctx, store.LocalUserID, s); err != nil || it == nil || it.Episode != 1 || how != ByProgress {
		t.Errorf("%+v %q %v", it, how, err)
	}
	s.Length = 54 * time.Minute
	if it, _, _ := id.Auto(ctx, store.LocalUserID, s); it == nil {
		t.Error("54 min of 50: the same episode with its credits")
	}
	s.Length = 25 * time.Minute
	if it, _, _ := id.Auto(ctx, store.LocalUserID, s); it != nil {
		t.Errorf("25 min is not a 50 min episode: %+v", it)
	}
	s.Length = 0
	far := 90 * time.Minute
	s.Position = &far
	if it, _, _ := id.Auto(ctx, store.LocalUserID, s); it != nil {
		t.Errorf("90 min into a 50 min episode: %+v", it)
	}
}

type episodeNames struct {
	*fakeCatalog
	names map[int][]string
}

func (c episodeNames) EpisodeNames(_ context.Context, _, _, episode int) ([]string, error) {
	return c.names[episode], nil
}

// An episode is found by its name in any language TMDB has, and by
// TheTVDB's name when TMDB has none.
func TestAutoEpisodeNameInAnyLanguage(t *testing.T) {
	id, _ := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	c.titles["tv:9"] = Title{Kind: Show, TMDB: 9, TVDB: 484373, Title: "Infamia", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 4}}}
	c.searches["Infamia"] = []Title{c.titles["tv:9"]}
	c.seasons["9:1"] = []Episode{{Number: 1, Name: "Agua"}, {Number: 2, Name: "Fuego"}, {Number: 3, Name: "Episode 3"}, {Number: 4, Name: "Episode 4"}}
	id.Catalog = episodeNames{c, map[int][]string{1: {"Water", "Episodio 1"}, 2: {"불의 노래"}}}
	asked := 0
	id.EpisodeRuntimes = []RuntimeSource{{Name: "TheTVDB", Get: func(_ context.Context, it model.Item) (EpisodeFacts, error) {
		if it.TVDB != 484373 {
			t.Errorf("asked for %+v", it)
		}
		if it.Episode < 3 {
			return EpisodeFacts{}, nil // Item asks for their length
		}
		asked++
		return EpisodeFacts{Name: map[int]string{3: "Kantuz", 4: "Episodio 4"}[it.Episode]}, nil
	}}}
	for name, want := range map[string]int{"Agua": 1, "Water": 1, "불의 노래": 2, "Kantuz": 3} {
		it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo(name, "Infamia"))
		if err != nil || it == nil || it.Episode != want || how != ByMatch {
			t.Errorf("%s: %+v %q %v", name, it, how, err)
		}
	}
	if asked == 0 {
		t.Error("TheTVDB not asked")
	}
	// A translated name keeps names and places; that tells more than the order.
	id.Catalog = episodeNames{c, map[int][]string{1: {"Agua"}, 2: {"La navaja de Ockham"}, 3: {"El regreso de Infamia"}}}
	for name, want := range map[string]int{"Ockham's Razor": 2, "Infamia Returns": 1} {
		it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo(name, "Infamia"))
		if err != nil || it == nil || it.Episode != want || how != ByProgress {
			t.Errorf("%s: %+v %q %v", name, it, how, err)
		}
	}
}

func TestAutoTheOneEpisodeTMDBHasNotNamed(t *testing.T) {
	id, st := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	colosio := Title{Kind: Show, TMDB: 316961, Title: "Colosio: Political Assassination", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 3}}}
	c.titles["tv:316961"] = colosio
	c.searches["Colosio: Political Assassination"] = []Title{colosio}
	c.seasons["316961:1"] = []Episode{
		{Number: 1, Name: "The Condemned Man", AirDate: "2026-03-19"},
		{Number: 2, Name: "The Intellectual Author", AirDate: "2026-03-26"},
		{Number: 3, Name: "Episode 3", AirDate: "2026-04-02"},
	}
	ctx := context.Background()
	it, how, err := id.Auto(ctx, store.LocalUserID, hbo("The Second Shooter", "Colosio: Political Assassination"))
	if err != nil || it == nil || it.Episode != 3 || how != ByProgress {
		t.Fatalf("nothing of it watched, a guess: %+v %q %v", it, how, err)
	}
	// Right after E2 it is sure.
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream"}, "", time.Now().Add(-time.Hour))
	st.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "Colosio", TMDB: 316961, Season: 1, Episode: 2}}}, nil, time.Now())
	it, how, err = id.Auto(ctx, store.LocalUserID, hbo("The Second Shooter", "Colosio: Political Assassination"))
	if err != nil || it == nil || it.TMDB != 316961 || it.Season != 1 || it.Episode != 3 || how != ByMatch {
		t.Fatalf("%+v %q %v", it, how, err)
	}
	// A name close to a named episode is not taken for the unnamed one.
	if it, _, _ := id.Auto(ctx, store.LocalUserID, hbo("The Intellectual Authors", "Colosio: Political Assassination")); it != nil && it.Episode == 3 {
		t.Errorf("near name went to E3: %+v", it)
	}
	// Two unnamed episodes: the one after your last, a guess.
	c.seasons["316961:1"] = append(c.seasons["316961:1"], Episode{Number: 4, Name: "Episode 4", AirDate: "2026-04-09"})
	if it, how, _ := id.Auto(ctx, store.LocalUserID, hbo("The Second Shooter", "Colosio: Political Assassination")); it == nil || it.Episode != 3 || how != ByProgress {
		t.Errorf("one of two unnamed: %+v %q", it, how)
	}
	// An unnamed episode not out yet does not count.
	c.seasons["316961:1"][3].AirDate = "2999-01-01"
	if it, _, _ := id.Auto(ctx, store.LocalUserID, hbo("The Second Shooter", "Colosio: Political Assassination")); it == nil || it.Episode != 3 {
		t.Errorf("unaired E4 got in the way: %+v", it)
	}
}

func TestAutoTubiContinuesTheShow(t *testing.T) {
	id, st := autoRig(t)
	ctx := context.Background()
	tubi := func(title string) *model.Session {
		return &model.Session{App: model.App{ID: "com.tubitv"}, Hint: model.Hint{Title: title}}
	}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, tubi("S02:E21 - Lauren")); it != nil {
		t.Errorf("no history yet, still identified %+v", it)
	}
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, _ := st.StartSession(ctx, dev, model.App{ID: "com.tubitv"}, "", time.Now().Add(-time.Hour))
	st.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "Intervention", TMDB: 1435, Season: 2, Episode: 20}}}, nil, time.Now())
	it, how, err := id.Auto(ctx, store.LocalUserID, tubi("S02:E21 - Lauren"))
	if err != nil || it == nil || it.TMDB != 1435 || it.Episode != 21 || how != ByContinuation {
		t.Fatalf("continuation: %+v %q %v", it, how, err)
	}
	// Tubi numbers "Kim" S3E2; TMDB has it as E3: the name wins.
	if it, _, _ := id.Auto(ctx, store.LocalUserID, tubi("S03:E02 - Kim")); it == nil || it.Season != 3 || it.Episode != 3 {
		t.Errorf("Kim: %+v", it)
	}
	// "Ryan" is in seasons 2 and 3: the app's season decides.
	if it, _, _ := id.Auto(ctx, store.LocalUserID, tubi("S03:E01 - Ryan")); it == nil || it.Season != 3 || it.Episode != 1 {
		t.Errorf("Ryan: %+v", it)
	}
	// Tubi gives part of the name ("Jason" is "Jason & Joy", 2026-12-22).
	id.Catalog.(*fakeCatalog).seasons["1435:3"] = append(id.Catalog.(*fakeCatalog).seasons["1435:3"],
		Episode{Number: 4, Name: "Follow Up: Ryan & Hubert"}, Episode{Number: 5, Name: "Jason & Joy"}, Episode{Number: 6, Name: "Ben & Josh"}, Episode{Number: 7, Name: "The Jason & Ben Special"})
	for title, want := range map[string]int{
		"S03:E05 - Jason": 5, "S03:E06 - Ben": 6, "S03:E05 - Josh": 6, "S03:E07 - Ben": 7,
		"S03:E05 - The": 0, "S03:E05 - Joyce": 0, "S03:E20 - Joy": 0,
	} {
		it, _, _ := id.Auto(ctx, store.LocalUserID, tubi(title))
		if got := 0; it != nil {
			got = it.Episode
			if got != want {
				t.Errorf("%s: E%d, want E%d", title, got, want)
			}
		} else if want != 0 {
			t.Errorf("%s: not identified, want E%d", title, want)
		}
	}
	// The name must match: a different show's episode is left alone.
	if it, _, _ := id.Auto(ctx, store.LocalUserID, tubi("S02:E21 - Somebody Else")); it != nil {
		t.Errorf("name mismatch identified %+v", it)
	}
}

func TestAutoYouTubeFilmStore(t *testing.T) {
	id, _ := autoRig(t)
	ctx := context.Background()
	yt := func(title, sub string) *model.Session {
		return &model.Session{App: model.App{ID: "com.google.android.youtube.tv"}, Hint: model.Hint{Title: title, Subtitle: sub}}
	}
	it, how, err := id.Auto(ctx, store.LocalUserID, yt("Missing From Fire Trail Road", "Películas y series de YouTube"))
	if err != nil || it == nil || it.TMDB != 555 || how != ByMatch {
		t.Fatalf("film store: %+v %q %v", it, how, err)
	}
	// Mexico's store name (2026-12: "Películas y TV de YouTube").
	if it, _, _ := id.Auto(ctx, store.LocalUserID, yt("Missing From Fire Trail Road", "Películas y TV de YouTube")); it == nil || it.TMDB != 555 {
		t.Errorf("store named 'y TV' not identified: %+v", it)
	}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, yt("Missing From Fire Trail Road", "Some channel")); it != nil {
		t.Errorf("a regular YouTube video identified: %+v", it)
	}
}

func TestAutoHBOEpisodeNameWordedDifferently(t *testing.T) {
	id, _ := autoRig(t)
	it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo("Devil in His Own Eyes", "Unseamly: The Investigation of Pete"))
	if err != nil || it == nil || it.Season != 1 || it.Episode != 2 || how != ByMatch {
		t.Fatalf("%+v %q %v", it, how, err)
	}
}

func TestTitleSimilarity(t *testing.T) {
	if r := titleSimilarity("in your own time", "in your time"); r < 0.8 {
		t.Errorf("subset: %v", r)
	}
	if r := titleSimilarity("fire and water", "mental evidence"); r >= 0.8 {
		t.Errorf("unrelated: %v", r)
	}
}

func TestAutoAliasForAShowNameGuessesTheEpisode(t *testing.T) {
	id, st := autoRig(t)
	ctx := context.Background()
	disney := &model.Session{App: model.App{ID: "com.disney.disneyplus"}, Hint: model.Hint{Title: "Looksmaxxing extremo"}}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, disney); it != nil {
		t.Fatalf("identified before any alias: %+v", it)
	}
	// you identified it once as the show and asked to remember
	st.SaveAlias(ctx, model.Alias{UserID: store.LocalUserID, AppID: "com.disney.disneyplus", MatchTitle: "Looksmaxxing extremo",
		Identity: model.Identity{Kind: model.KindEpisode, Title: "Unseamly", TMDB: 300101}}, time.Now())
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, _ := st.StartSession(ctx, dev, model.App{ID: "com.disney.disneyplus"}, "", time.Now().Add(-time.Hour))
	st.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: "Unseamly", TMDB: 300101, Season: 1, Episode: 1}}}, nil, time.Now())
	it, how, err := id.Auto(ctx, store.LocalUserID, disney)
	if err != nil || it == nil || it.TMDB != 300101 || it.Episode != 2 || how != ByProgress {
		t.Errorf("%+v %q %v", it, how, err)
	}
}

// HBO publishes a new series' unnamed episode as "Episode 1 / Stalked". A
// film called "Episode 1" is not it, and neither is one when two shows are
// called "Stalked" (ambiguous is not unknown).
func TestAutoPlaceholderEpisodeIsNotAFilm(t *testing.T) {
	film := Title{Kind: Movie, TMDB: 497784, Title: "Episode 1", Year: 2003}
	stalkedFilm := Title{Kind: Movie, TMDB: 291625, Title: "Stalked", Year: 1994}
	a := Title{Kind: Show, TMDB: 321615, Title: "Stalked", Year: 2026}
	b := Title{Kind: Show, TMDB: 154808, Title: "Stalked", Year: 2018}
	a.Seasons, b.Seasons = []Season{{1, 3}}, []Season{{1, 2}}
	cat := &fakeCatalog{titles: map[string]Title{"movie:497784": film, "tv:321615": a, "tv:154808": b},
		seasons: map[string][]Episode{
			"321615:1": {{Number: 1, Name: "Episode 1"}, {Number: 2, Name: "Episode 2"}, {Number: 3, Name: "Episode 3"}},
			"154808:1": {{Number: 1, Name: "Let's Go Camping!"}, {Number: 2, Name: "The Call"}},
		}, searches: map[string][]Title{
			"Episode 1": {film}, "Stalked": {a, stalkedFilm, b},
		}}
	id := &Identifier{Catalog: cat}
	ctx := context.Background()
	// Of the two "Stalked", only the 2026 one has an episode called that.
	if it, how, err := id.Auto(ctx, store.LocalUserID, hbo("Episode 1", "Stalked")); err != nil || it == nil ||
		it.TMDB != 321615 || it.Season != 1 || it.Episode != 1 || how != ByMatch {
		t.Fatalf("want Stalked (2026) S1E1, got %+v %q %v", it, how, err)
	}
	// An episode name both have, or neither: ask.
	cat.seasons["154808:1"] = append(cat.seasons["154808:1"], Episode{Number: 3, Name: "Episode 2"})
	if it, _, _ := id.Auto(ctx, store.LocalUserID, hbo("Episode 2", "Stalked")); it != nil {
		t.Fatalf("both shows have it, still picked %+v", it)
	}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, hbo("Nowhere", "Stalked")); it != nil {
		t.Fatalf("neither has it, still picked %+v", it)
	}
	// Not a placeholder, but the subtitle names two shows: still not the film.
	cat.searches["Pilot Night"] = []Title{{Kind: Movie, TMDB: 497784, Title: "Pilot Night"}}
	if it, _, _ := id.Auto(ctx, store.LocalUserID, hbo("Pilot Night", "Stalked")); it != nil {
		t.Fatalf("ambiguous show treated as no show: %+v", it)
	}
	// With no show by that name, the film is still found.
	if it, how, _ := id.Auto(ctx, store.LocalUserID, hbo("Episode 1", "")); it == nil || it.TMDB != 497784 || how != ByMatch {
		t.Fatalf("a film alone by its name: %+v %q", it, how)
	}
}

func TestPlaceholderNamesInOtherLanguages(t *testing.T) {
	for _, n := range []string{"Episode 1", "Episodio 2", "Episódio 3", "Épisode 4", "Folge 5", "Capitolo 6", "Chapitre 7"} {
		if !rePlaceholder.MatchString(n) {
			t.Errorf("%q is a placeholder", n)
		}
	}
	for _, n := range []string{"Folgen", "The Episode", "Chapitre premier"} {
		if rePlaceholder.MatchString(n) {
			t.Errorf("%q is a real name", n)
		}
	}
}

// Your language is Spanish, the app publishes English (HBO Max in Mexico)
// and the show is Korean: TMDB names it in Spanish and Korean, and its
// English name is what matches. Its episode names too.
func TestAutoEnglishNamesWhenYourLanguageIsAnother(t *testing.T) {
	show := Title{Kind: Show, TMDB: 93405, Title: "El juego del calamar", OriginalTitle: "오징어 게임", AltNames: []string{"Squid Game"},
		Seasons: []Season{{1, 2}}}
	cat := &fakeCatalog{
		titles:   map[string]Title{"tv:93405": show},
		searches: map[string][]Title{"Squid Game": {show}, "Red Light, Green Light": nil},
		seasons: map[string][]Episode{"93405:1": {
			{Number: 1, Name: "Luz roja, luz verde", AltNames: []string{"Red Light, Green Light"}},
			{Number: 2, Name: "Infierno", AltNames: []string{"Hell"}}}},
	}
	id := &Identifier{Catalog: cat}
	it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo("Red Light, Green Light", "Squid Game"))
	if err != nil || it == nil || it.TMDB != 93405 || it.Season != 1 || it.Episode != 1 || how != ByMatch {
		t.Fatalf("want Squid Game S1E1 by its English names, got %+v %q %v", it, how, err)
	}
	// The Spanish names still match.
	cat.searches["El juego del calamar"] = []Title{show}
	it, _, _ = id.Auto(context.Background(), store.LocalUserID, hbo("Infierno", "El juego del calamar"))
	if it == nil || it.Episode != 2 {
		t.Fatalf("Spanish names: %+v", it)
	}
	// An episode name close to one in either language, but only one episode.
	it, _, _ = id.Auto(context.Background(), store.LocalUserID, hbo("Red Light Green Light!", "Squid Game"))
	if it == nil || it.Episode != 1 {
		t.Fatalf("close English name: %+v", it)
	}
}

func TestAutoCommaInTheEpisodeName(t *testing.T) {
	id, _ := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	evil := Title{Kind: Show, TMDB: 315837, Title: "Evil Lives Here: My Child the Killer", Seasons: []Season{{Number: 1, Episodes: 8}}}
	c.titles["tv:315837"] = evil
	c.searches["Evil Lives Here: My Child the Killer"] = []Title{evil}
	c.seasons["315837:1"] = []Episode{{Number: 6, Name: "Drive To Kill"}, {Number: 7, Name: "One Child in Heaven, One in Jail"}}
	c.searches["One Child in Heaven"] = []Title{{Kind: Movie, TMDB: 9001, Title: "One Child in Heaven"}}
	c.titles["movie:9001"] = Title{Kind: Movie, TMDB: 9001, Title: "One Child in Heaven"}

	// what the old reader made of it: the show's name lost after the comma
	// is not there at all, so this one must not turn into the film
	it, _, err := id.Auto(context.Background(), store.LocalUserID, hbo("One Child in Heaven", "One in Jail, Evil Lives Here: My Child the Killer"))
	if err != nil || it == nil || it.TMDB != 315837 || it.Episode != 7 {
		t.Fatalf("another split finds the episode: %+v %v", it, err)
	}
}

func TestAutoTitleWithItsYear(t *testing.T) {
	id, _ := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	old := Title{Kind: Movie, TMDB: 9001, Title: "Rocketman", Year: 1997}
	elton := Title{Kind: Movie, TMDB: 504608, Title: "Rocketman", Year: 2019}
	for _, x := range []Title{old, elton} {
		c.titles[string(x.Kind)+":"+itoa(x.TMDB)] = x
	}
	c.searches["Rocketman"] = []Title{old, elton}
	pluto := func(title string) *model.Session {
		return &model.Session{App: model.App{ID: "web.pluto"}, Hint: model.Hint{Title: title}}
	}
	if it, _, err := id.Auto(context.Background(), store.LocalUserID, pluto("Rocketman")); err != nil || it != nil {
		t.Fatalf("two films and no year: %+v %v", it, err)
	}
	it, how, err := id.Auto(context.Background(), store.LocalUserID, pluto("Rocketman (2019)"))
	if err != nil || it == nil || it.TMDB != 504608 || how != ByMatch {
		t.Fatalf("with the year: %+v %q %v", it, how, err)
	}
	// a translated title that TMDB knows only as another year's film
	c.searches["Amigos con Derechos"] = []Title{{Kind: Movie, TMDB: 815513, Title: "Friends With Benefits", Year: 2015, AltNames: []string{"Amigos con derechos"}}}
	if it, _, err := id.Auto(context.Background(), store.LocalUserID, pluto("Amigos con Derechos (2011)")); err != nil || it != nil {
		t.Fatalf("a film of another year: %+v %v", it, err)
	}
}

// Tubi names a dubbed show "Madre (Doblado)": the tag is not its name.
func TestAutoDubTag(t *testing.T) {
	id, _ := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	madre := Title{Kind: Show, TMDB: 67841, Title: "Madre", Year: 2016, Seasons: []Season{{Number: 1, Episodes: 20}}}
	c.titles[string(madre.Kind)+":67841"] = madre
	c.seasons["67841:1"] = []Episode{{Number: 1, Name: "Zeynep y Melek"}}
	c.searches["Madre"] = []Title{madre}
	s := &model.Session{App: model.App{ID: "web.tubi"}, Hint: model.Hint{Title: "Madre (Doblado) S01:E01 - Zeynep y Melek"}}
	it, _, err := id.Auto(context.Background(), store.LocalUserID, s)
	if err != nil || it == nil || it.TMDB != 67841 || it.Season != 1 || it.Episode != 1 {
		t.Fatalf("%+v %v", it, err)
	}
	for in, want := range map[string]string{"Madre (Doblado)": "Madre", "Dark [Dubbed]": "Dark", "(Doblado)": "(Doblado)", "Sub Zero": "Sub Zero",
		"The Lord of the Rings: The Rings of Power - Season 3": "The Lord of the Rings: The Rings of Power",
		"Dark: Temporada 2": "Dark", "Season 3": "Season 3",
		// other languages
		"Lupin (VF)": "Lupin", "Dark (Dublado)": "Dark", "Dark [OmU]": "Dark", "Gomorra (Doppiato)": "Gomorra",
		"Muhteşem Yüzyıl - Türkçe Dublaj": "Muhteşem Yüzyıl", "Слово пацана (Дубляж)": "Слово пацана",
		"進撃の巨人 (吹替版)": "進撃の巨人", "Dark 2. Staffel": "Dark", "La casa de papel 3ª temporada": "La casa de papel",
		"Lupin - Saison 2": "Lupin", "Haikyu!! 2nd Season": "Haikyu!!", "進撃の巨人 シーズン2": "進撃の巨人",
		"鬼灭之刃 第2季": "鬼灭之刃", "오징어 게임 시즌 2": "오징어 게임", "Слово пацана, сезон 1": "Слово пацана",
		"Dark - Season 2 (Dubbed)": "Dark", "Babylon Berlin": "Babylon Berlin", "Ocean's 11": "Ocean's 11",
		"Vo": "Vo", "Lupin (Ｖ Ｆ)": "Lupin (V F)"} {
		if got := dropLangTag(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

// peopleCatalog is altCatalog plus the films each person made.
type peopleCatalog struct {
	*altCatalog
	films map[string][]Title
}

func (p *peopleCatalog) PersonMovies(_ context.Context, name string) ([]Title, error) {
	return p.films[name], nil
}

// Pages in Spanish name films by their Latin American title, which TMDB may
// not list: the year, the other names of that year's films, and the people
// the page names find it.
func TestAutoTranslatedFilm(t *testing.T) {
	other := Title{Kind: Movie, TMDB: 815513, Title: "Friends With Benefits", Year: 2015, AltNames: []string{"Amigos con derechos"}}
	nsa := Title{Kind: Movie, TMDB: 41630, Title: "No Strings Attached", Year: 2011}
	choc := Title{Kind: Movie, TMDB: 572154, Title: "Love, Romance & Chocolate", Year: 2019}
	another := Title{Kind: Movie, TMDB: 600001, Title: "A Hallmark Film", Year: 2019}
	fc := &fakeCatalog{
		titles: map[string]Title{"movie:41630": nsa, "movie:815513": other, "movie:572154": choc, "movie:600001": another},
		searches: map[string][]Title{
			"Amigos con Derechos":       {other, nsa},
			"Amor, romance y chocolate": nil,
		},
	}
	cat := &peopleCatalog{
		altCatalog: &altCatalog{fakeCatalog: fc, alt: map[int][]string{41630: {"Amigos con derechos", "Sin compromiso"}}},
		films: map[string][]Title{
			"Jonathan Wright": {choc, {Kind: Movie, TMDB: 1, Title: "Earlier", Year: 2015}},
			"Lacey Chabert":   {choc, another},
		},
	}
	id := &Identifier{Catalog: cat}
	pluto := func(title string, people ...string) *model.Session {
		return &model.Session{App: model.App{ID: "web.pluto"}, Hint: model.Hint{Title: title, People: people}}
	}
	ctx := context.Background()
	if it, _, err := id.Auto(ctx, store.LocalUserID, pluto("Amigos con Derechos (2011)")); err != nil || it == nil || it.TMDB != 41630 {
		t.Fatalf("by its other name in that year: %+v %v", it, err)
	}
	if it, _, err := id.Auto(ctx, store.LocalUserID, pluto("Amor, romance y chocolate (2019)", "Jonathan Wright", "Lacey Chabert")); err != nil || it == nil || it.TMDB != 572154 {
		t.Fatalf("by its director and lead: %+v %v", it, err)
	}
	// the lead alone made two films that year: not sure, ask
	if it, _, err := id.Auto(ctx, store.LocalUserID, pluto("Amor, romance y chocolate (2019)", "Lacey Chabert")); err != nil || it != nil {
		t.Fatalf("two films that year: %+v %v", it, err)
	}
	// no year from the page: the people are not enough
	if it, _, err := id.Auto(ctx, store.LocalUserID, pluto("Amor, romance y chocolate", "Jonathan Wright")); err != nil || it != nil {
		t.Fatalf("no year: %+v %v", it, err)
	}
}

// Two shows called Infamia; HBO Max says "Water" for the episode TMDB has as
// "Agua", and the rest have no name there yet.
func TestAutoNamesakeOnTheServiceWithUnnamedEpisodes(t *testing.T) {
	id, st := autoRig(t)
	c := id.Catalog.(*fakeCatalog)
	hboShow := Title{Kind: Show, TMDB: 315222, Title: "Infamy", OriginalTitle: "Infamia", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 4}}}
	other := Title{Kind: Show, TMDB: 230371, Title: "Infamy", OriginalTitle: "Infamia", Year: 2023, Seasons: []Season{{Number: 1, Episodes: 2}}}
	c.titles["tv:315222"], c.titles["tv:230371"] = hboShow, other
	c.searches["Infamia"] = []Title{hboShow, other}
	c.seasons["315222:1"] = []Episode{{Number: 1, Name: "Agua", Runtime: 53}, {Number: 2, Name: "Episode 2", Runtime: 53},
		{Number: 3, Name: "Episode 3", Runtime: 53}, {Number: 4, Name: "Episode 4", AirDate: "2999-01-01"}}
	c.seasons["230371:1"] = []Episode{{Number: 1, Name: "Episode 1"}, {Number: 2, Name: "Episode 2"}}
	max := ProvidersOf("com.wbd.stream")[0]
	pc := &providerCatalog{fakeCatalog: c, where: map[string]map[string][]int{"tv:315222": {"MX": {max}}, "tv:230371": {"MX": {8}}}}
	id.Catalog, id.Region = pc, "MX"
	ctx := context.Background()
	auto := func(title string) (*model.Item, Method) {
		t.Helper()
		it, how, err := id.Auto(ctx, store.LocalUserID, hbo(title, "Infamia"))
		if err != nil {
			t.Fatal(err)
		}
		return it, how
	}
	if it, how := auto("Water"); it == nil || it.TMDB != 315222 || it.Episode != 1 || how != ByProgress {
		t.Errorf("nothing of it watched, E1 is a guess: %+v %q", it, how)
	}
	if it, how := auto("Agua"); it == nil || it.TMDB != 315222 || it.Episode != 1 || how != ByMatch {
		t.Errorf("by name: %+v %q", it, how)
	}
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	watched := func(title string, it model.Item, at time.Time) {
		t.Helper()
		sess, err := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream"}, "", at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB().Exec("UPDATE sessions SET hint_title = ?, hint_extra = 'Infamia' WHERE id = ?", title, sess.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.Identify(ctx, sess.ID, []model.Item{it}, nil, at); err != nil {
			t.Fatal(err)
		}
	}
	e1 := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Infamy", TMDB: 315222, Season: 1, Episode: 1}}
	watched("Water", e1, time.Now().Add(-3*time.Hour))
	if it, how := auto("Water"); it == nil || it.Episode != 1 || how != ByService {
		t.Errorf("you said what Water is: %+v %q", it, how)
	}
	it, how := auto("Fire")
	if it == nil || it.TMDB != 315222 || it.Episode != 2 || how != ByProgress {
		t.Fatalf("after E1: %+v %q", it, how)
	}
	it.Guessed = true
	watched("Fire", *it, time.Now().Add(-2*time.Hour))
	if it, how := auto("Fire"); it == nil || it.Episode != 2 || how != ByProgress {
		t.Errorf("the same title again is the same guess, not the next: %+v %q", it, how)
	}
	e3 := e1
	e3.Episode = 3
	watched("Air", e3, time.Now().Add(-time.Hour))
	if it, _ := auto("Earth"); it != nil {
		t.Errorf("E4 is not out: %+v", it)
	}
	// As TMDB has them: the new one nowhere yet, the other only on Netflix.
	pc.where = map[string]map[string][]int{"tv:230371": {"MX": {8}}}
	if it, _ := auto("Fire"); it == nil || it.TMDB != 315222 {
		t.Errorf("no services listed for the new one: %+v", it)
	}
	// Both on the service: asks.
	pc.where["tv:315222"] = map[string][]int{"MX": {max}}
	pc.where["tv:230371"] = map[string][]int{"MX": {max}}
	if it, _ := auto("Fire"); it != nil {
		t.Errorf("two Infamias on the service: %+v", it)
	}
}

// "Abyss" right after finishing E3 is E4 ("Abismo"), with nothing to confirm;
// not after an E3 left halfway, long ago, guessed, or in another app.
func TestAutoGoesOnAfterAFinishedEpisode(t *testing.T) {
	for name, c := range map[string]struct {
		app     string
		ago     time.Duration
		pos     time.Duration
		guessed bool
		want    Method
	}{
		"finished":    {"com.wbd.stream", 2 * time.Hour, 52 * time.Minute, false, ByContinuation},
		"halfway":     {"com.wbd.stream", 2 * time.Hour, 20 * time.Minute, false, ByProgress},
		"long ago":    {"com.wbd.stream", 30 * 24 * time.Hour, 52 * time.Minute, false, ByProgress},
		"a guess":     {"com.wbd.stream", 2 * time.Hour, 52 * time.Minute, true, ByProgress},
		"another app": {"com.netflix.ninja", 2 * time.Hour, 52 * time.Minute, false, ByProgress},
	} {
		id, st := autoRig(t)
		f := id.Catalog.(*fakeCatalog)
		f.titles["tv:9"] = Title{Kind: Show, TMDB: 9, Title: "Infamia", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 5}}}
		f.searches["Infamia"] = []Title{f.titles["tv:9"]}
		f.seasons["9:1"] = []Episode{{Number: 1, Name: "Agua"}, {Number: 2, Name: "Fuego"}, {Number: 3, Name: "Kantuz"},
			{Number: 4, Name: "Abismo"}, {Number: 5, Name: "Tierra"}}
		ctx, at := context.Background(), time.Now().Add(-c.ago)
		dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
		sess, err := st.StartSession(ctx, dev, model.App{ID: c.app}, "", at)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetPosition(ctx, sess.ID, c.pos); err != nil {
			t.Fatal(err)
		}
		e3 := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Infamia", TMDB: 9, Season: 1, Episode: 3}, RuntimeMinutes: 53, Guessed: c.guessed}
		if err := st.Identify(ctx, sess.ID, []model.Item{e3}, nil, at); err != nil {
			t.Fatal(err)
		}
		it, how, err := id.Auto(ctx, store.LocalUserID, hbo("Abyss", "Infamia"))
		if err != nil || it == nil || it.Episode != 4 || how != c.want {
			t.Errorf("%s: %+v %q %v", name, it, how, err)
		}
	}
}

// Watching an episode again: its name is known from the first time, so it is
// that one, not the one after your last.
func TestAutoWatchingAnEpisodeAgain(t *testing.T) {
	id, st := autoRig(t)
	f := id.Catalog.(*fakeCatalog)
	f.titles["tv:9"] = Title{Kind: Show, TMDB: 9, Title: "Infamia", Year: 2026, Seasons: []Season{{Number: 1, Episodes: 4}}}
	f.searches["Infamia"] = []Title{f.titles["tv:9"]}
	f.seasons["9:1"] = []Episode{{Number: 1, Name: "Agua"}, {Number: 2, Name: "Fuego"}, {Number: 3, Name: "Tierra"}, {Number: 4, Name: "Abismo"}}
	ctx := context.Background()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	for n, title := range []string{"Water", "Fire", "Earth"} {
		at := time.Now().Add(time.Duration(n-5) * time.Hour)
		sess, err := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream"}, "", at)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetHint(ctx, sess.ID, model.Hint{Title: title, Subtitle: "Infamia"}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetPosition(ctx, sess.ID, 52*time.Minute); err != nil {
			t.Fatal(err)
		}
		e := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Infamia", TMDB: 9, Season: 1, Episode: n + 1}, RuntimeMinutes: 53}
		if err := st.Identify(ctx, sess.ID, []model.Item{e}, nil, at); err != nil {
			t.Fatal(err)
		}
	}
	for title, want := range map[string]int{"Water": 1, "Earth": 3, "Abyss": 4} {
		it, how, err := id.Auto(ctx, store.LocalUserID, hbo(title, "Infamia"))
		if err != nil || it == nil || it.Episode != want || how.Guessed() {
			t.Errorf("%s: %+v %q %v", title, it, how, err)
		}
	}
}

// HBO Max names these episodes as the show with a number (2026-12-20): the
// number says which, in whatever order they are watched.
func TestAutoShowNameAndNumber(t *testing.T) {
	const name = "Love Has Won: The Cult of Mother God"
	for _, c := range []struct {
		title   string
		seasons []Season
		want    int
		how     Method
	}{
		{name + " 02", []Season{{Number: 1, Episodes: 3}}, 2, ByMatch},
		{name + " 03", []Season{{Number: 1, Episodes: 3}}, 3, ByMatch},
		{name + " - Episode 3", []Season{{Number: 0, Episodes: 5}, {Number: 1, Episodes: 3}}, 3, ByMatch},
		{name + " 01", []Season{{Number: 1, Episodes: 3}, {Number: 2, Episodes: 3}}, 1, ByMatch}, // none seen: S1E1 is next
		{name + " 03", []Season{{Number: 1, Episodes: 3}, {Number: 2, Episodes: 3}}, 3, ByProgress},
		{name + " 07", []Season{{Number: 1, Episodes: 3}}, 1, ByProgress}, // no such episode: the next, a guess
		{"Another Cult 02", []Season{{Number: 1, Episodes: 3}}, 1, ByProgress},
	} {
		id, _ := autoRig(t)
		f := id.Catalog.(*fakeCatalog)
		f.titles["tv:238179"] = Title{Kind: Show, TMDB: 238179, Title: name, Year: 2023, Seasons: c.seasons}
		f.searches[name] = []Title{f.titles["tv:238179"]}
		for _, se := range c.seasons {
			f.seasons[fmt.Sprintf("238179:%d", se.Number)] = []Episode{{Number: 1, Name: "Episode 1", AirDate: "2023-11-13"},
				{Number: 2, Name: "Episode 2", AirDate: "2023-11-20"}, {Number: 3, Name: "Episode 3", AirDate: "2023-11-27"}}
		}
		it, how, err := id.Auto(context.Background(), store.LocalUserID, hbo(c.title, name))
		if err != nil || it == nil || it.Season != 1 || it.Episode != c.want || how != c.how {
			t.Errorf("%s, %d seasons: %+v %q %v", c.title, len(c.seasons), it, how, err)
		}
	}
}
