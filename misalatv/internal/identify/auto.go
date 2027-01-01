package identify

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// History is what Auto needs to know about what you watched before.
// *store.Store is one.
type History interface {
	// LastEpisode is the furthest episode of a show (by TMDB id) you watched.
	LastEpisode(ctx context.Context, userID int64, tmdb int) (season, episode int, ok bool, err error)
	// RecentShow is the show of the latest identified episode in an app since a time.
	RecentShow(ctx context.Context, userID int64, appID string, since time.Time) (*model.Identity, error)
}

// reFullFilm is a YouTube video that says it is a whole film, uploaded by
// whoever distributes it ("Dave Not Coming Back | FULL DOCUMENTARY",
// "FULL MOVIE: …", "… (Película completa)"): what is left is the film's
// name, identified only by an exact match, like any app's title.
var reFullFilm = regexp.MustCompile(`(?i)^\s*(?:(?:free\s+)?full(?:[\s-]+length)?\s+(?:documentary|movie|film)|documental\s+completo|pel[ií]cula\s+completa)\s*[:|\-–—]\s*(.+?)\s*$|^\s*(.+?)\s*(?:[|\-–—:]\s*|[(\[]\s*)(?:(?:free\s+)?full(?:[\s-]+length)?\s+(?:documentary|movie|film)|documental\s+completo|pel[ií]cula\s+completa)(?:\s*[)\]])?(?:\s*[|\-–—]\s*.*)?\s*$`)

// fullFilm is the film's name in a YouTube video that says it is a whole
// film, or "".
func fullFilm(title string) string {
	m := reFullFilm.FindStringSubmatch(title)
	if m == nil {
		return ""
	}
	if m[1] != "" {
		return m[1]
	}
	return m[2]
}

// YouTubeMovieChannels are the names YouTube gives its own film and series
// store: a video there is a real film, so it is identified like any app.
var YouTubeMovieChannels = map[string]bool{
	"películas y series de youtube": true,
	"películas y tv de youtube":     true,
	"películas de youtube":          true,
	"youtube movies":                true,
	"youtube movies & tv":           true,
	"youtube movies and tv":         true,
	"filmes e séries do youtube":    true,
}

// Season and episode words, by language. A word may start with a letter
// RE2's \b does not see (é, ö), so a reference starts after the beginning or
// any character that is not a letter or digit.
const (
	seasonWords  = `season|temporada|saison|staffel|stagione|sezon|seizoen|säsong|sæson|sesong|kausi|évad|sezóna|сезон|σεζόν|σαιζόν`
	episodeWords = `episode|episodio|episódio|épisode|capítulo|cap\.?|ep\.?|folge|puntata|bölüm|aflevering|avsnitt|afsnit|jakso|` +
		`odcinek|epizod|epizód|rész|díl|серия|эпизод|серія|епізод|επεισόδιο`
	nb = `(?:^|[^\pL\pN])` // not inside a word
)

var (
	// Everywhere a season and an episode are written down: "S02:E21 - Lauren",
	// "S1 E2", "S01E02", "T1:E2", "S1 É5", "1x02", "Season 1: Episode 2" and
	// its kin in Spanish, Portuguese, French, German, Italian, Turkish, Dutch,
	// Nordic, Polish, Hungarian, Czech, Russian, Ukrainian and Greek ("1 сезон
	// 2 серия" too), Chinese and Japanese ("第2季 第5集", "シーズン1 第3話"),
	// Korean ("시즌 2 4화"), Arabic ("الموسم 2 الحلقة 3"), Hebrew ("עונה 1 פרק 2"),
	// Thai ("ซีซั่น 1 ตอนที่ 2") and Hindi ("सीज़न 1 एपिसोड 2"). The text is
	// folded first (foldText): full-width and other digits are 0-9.
	reEpisodeRef = regexp.MustCompile(`(?i)(?:` + strings.Join([]string{
		nb + `[st](\d{1,2})\s*[:.\-]?\s*[eé](?:p|pisode|pisodio|pisódio)?\.?\s*(\d{1,3})\b`,
		nb + `(?:` + seasonWords + `)\s*(\d{1,2})\s*[:,.\-]?\s*(?:` + episodeWords + `)\s*(\d{1,3})\b`,
		nb + `(\d{1,2})\s*(?:` + seasonWords + `)\s*[:,.\-]?\s*(\d{1,3})\s*(?:` + episodeWords + `)`,
		`\b(\d{1,2})x(\d{2,3})\b`,
		`第\s*(\d{1,2})\s*[季期部]\s*[:,.\-]?\s*第?\s*(\d{1,3})\s*[集話话回]`,
		`シーズン\s*(\d{1,2})\s*[:,.\-]?\s*(?:第\s*(\d{1,3})\s*[話回]|エピソード\s*(\d{1,3}))`,
		`시즌\s*(\d{1,2})\s*[:,.\-]?\s*(?:에피소드\s*(\d{1,3})|(\d{1,3})\s*[화회])`,
		`الموسم\s*(\d{1,2})\s*[:,.\-،]?\s*الحلقة\s*(\d{1,3})`,
		`עונה\s*(\d{1,2})\s*[:,.\-]?\s*פרק\s*(\d{1,3})`,
		`ซีซั่น\s*(\d{1,2})\s*[:,.\-]?\s*ตอนที่\s*(\d{1,3})`,
		`(?:सीज\x{093C}?न|सीजन)\s*(\d{1,2})\s*[:,.\-]?\s*(?:एपिसोड|भाग)\s*(\d{1,3})`,
	}, "|") + `)`)
	// "Episode 1" and its kin: a name TMDB (or the app) gives before the real
	// one is known. In the languages above, plus "第3話" / "第3集", "3화" and
	// Hungarian / Czech "3. rész" / "3. díl".
	rePlaceholder = regexp.MustCompile(`(?i)^\s*(?:` + strings.Join([]string{
		`(?:` + episodeWords + `|capitolo|chapitre|chapter|الحلقة|פרק|ตอนที่|एपिसोड|에피소드|エピソード)\s*\d+`,
		`第\s*\d+\s*[集話话回]`,
		`\d+\s*[화회]`,
		`\d+\.\s*(?:rész|díl|bölüm|epizód)`,
		`(?:tba|tbd)?`,
	}, "|") + `)\s*$`)
)

// foldText makes what apps publish readable to the patterns: full-width
// letters and digits (Japanese and Chinese TVs) become plain ones, and any
// script's digits become 0-9 ("الحلقة ٣" → "الحلقة 3").
func foldText(s string) string {
	s = norm.NFKC.String(s)
	return strings.Map(func(r rune) rune {
		if r > '9' && unicode.IsDigit(r) {
			// Unicode keeps each script's digits in runs of ten from its zero.
			for z := r; z >= r-9; z-- {
				if !unicode.IsDigit(z) {
					return '0' + (r - z - 1)
				}
			}
		}
		return r
	}, s)
}

// onlyPlaceholders: no part of the hint names anything ("Episode 1",
// "S1:E1 - Episode 1", as Netflix's phone app gives): searching TMDB for
// it finds a show called "Episode 1".
func onlyPlaceholders(h model.Hint) bool {
	if strings.TrimSpace(h.Title) == "" || strings.TrimSpace(h.Subtitle) == "" {
		// nothing to search, or a title alone: a film can be called "Episode 1"
		return false
	}
	for _, part := range []string{h.Title, h.Subtitle} {
		if _, _, rest, ok := parseEpisodeRef(part); ok {
			part = rest
		}
		if strings.TrimSpace(part) != "" && !isPlaceholder(part) {
			return false
		}
	}
	return true
}

// isPlaceholder: the name is "Episode 3" or its kin, not a real name.
func isPlaceholder(name string) bool { return rePlaceholder.MatchString(foldText(name)) }

// parseEpisodeRef finds a season/episode reference and returns the text
// around it (the episode's name, or the show's) with separators trimmed.
func parseEpisodeRef(s string) (season, episode int, rest string, ok bool) {
	season, episode, before, after, ok := splitEpisodeRef(s)
	if !ok {
		return 0, 0, s, false
	}
	return season, episode, strings.TrimSpace(before + " " + after), true
}

// splitEpisodeRef is parseEpisodeRef keeping apart the text before the
// reference (the show's name: "Ozark S01E02") and after it (the episode's:
// "S02:E21 - Lauren").
func splitEpisodeRef(s string) (season, episode int, before, after string, ok bool) {
	s = foldText(s)
	m := reEpisodeRef.FindStringSubmatchIndex(s)
	if m == nil {
		return 0, 0, "", "", false
	}
	// Each way of writing it has its own groups; the two that matched are
	// the season and the episode, in that order.
	var nums []int
	for i := 1; i < len(m)/2 && len(nums) < 2; i++ {
		if m[2*i] >= 0 {
			n, _ := strconv.Atoi(s[m[2*i]:m[2*i+1]])
			nums = append(nums, n)
		}
	}
	if len(nums) != 2 {
		return 0, 0, "", "", false
	}
	trim := func(x string) string { return strings.Join(strings.Fields(strings.Trim(x, " -–—:|·,.、")), " ") }
	return nums[0], nums[1], trim(s[:m[0]]), trim(s[m[1]:]), true
}

// Auto identifies a session from what its device published, when that is
// certain enough to send without asking. In order:
//
//  1. an alias you made for that name;
//  2. a season/episode in the text ("S02:E21 - Lauren", "Season 1: Episode
//     2"): the show is the other text, or, with no show name (Tubi), the show
//     you were watching in that app if that episode's name matches;
//  3. no episode: a film whose name is the title, the only one with it;
//  4. or a show whose name is the subtitle and whose episode has the title
//     as its name (HBO publishes "episode name / show"). When the show's
//     episodes have no names yet (new series: "Episode 1"), the episode
//     after your last one is a guess, ByProgress, not to be sent unconfirmed.
//
// Anything less certain is left for the user: a wrong guess reaches Trakt.
// YouTube titles are video names, so there only aliases and YouTube's own
// film store count.
func (id *Identifier) Auto(ctx context.Context, userID int64, s *model.Session) (*model.Item, Method, error) {
	if onlyPlaceholders(s.Hint) {
		return nil, "", nil // no show name to search by: left to the account's activity or to you
	}
	first, firstHow, err := id.auto(ctx, userID, s)
	if first != nil && firstHow == ByProgress && !plays(*first, s) {
		return nil, "", err
	}
	if err == nil && first != nil && firstHow == ByProgress {
		on, err := id.goesOn(ctx, userID, s, *first)
		if err != nil {
			return nil, "", err
		}
		if on {
			firstHow = ByContinuation
		}
	}
	if err != nil || (first != nil && first.Kind == model.KindEpisode) {
		return first, firstHow, err
	}
	// The box prints "title, subtitle" unquoted, so a comma in either name
	// leaves the split unsure: try the others ("Love, Death & Robots"). A
	// film found by a piece of the text gives way to a show and episode that
	// both match another split.
	for _, h := range otherSplits(s.Hint) {
		alt := *s
		alt.Hint = h
		it, how, err := id.auto(ctx, userID, &alt)
		if err != nil {
			return nil, "", err
		}
		// only show + episode name, both matching: a piece of a name alone
		// could be some film's title
		if it != nil && it.Kind == model.KindEpisode && how == ByMatch {
			return it, how, nil
		}
	}
	return first, firstHow, nil
}

// FinishedHistory knows what you finished last. *store.Store is one.
type FinishedHistory interface {
	// FinishedEpisode is the episode of show (TMDB id) you last played in an
	// app, between two times, when you finished it and it is not a guess.
	FinishedEpisode(ctx context.Context, userID int64, show int, appID string, since, before time.Time) (season, episode int, ok bool, err error)
}

// goesOnWithin is how long after finishing an episode another name in the
// same show is taken for the next one.
const goesOnWithin = 7 * 24 * time.Hour

// goesOn reports whether a guessed episode needs no confirming: the app
// names its episodes ("Abyss / Infamia"), it is another name than before,
// and it comes right after the one you just finished there.
func (id *Identifier) goesOn(ctx context.Context, userID int64, s *model.Session, it model.Item) (bool, error) {
	h, ok := id.History.(FinishedHistory)
	if !ok || it.Kind != model.KindEpisode || s.Hint.Title == "" || s.Hint.Subtitle == "" {
		return false, nil
	}
	before := s.StartedAt
	if before.IsZero() {
		before = time.Now()
	}
	season, episode, ok, err := h.FinishedEpisode(ctx, userID, it.TMDB, s.App.ID, before.Add(-goesOnWithin), before)
	if err != nil || !ok {
		return false, err
	}
	last := it
	last.Season, last.Episode = season, episode
	next, err := id.Next(ctx, last)
	if err != nil {
		return false, nil // no next one known: still a guess
	}
	return next.Season == it.Season && next.Episode == it.Episode, nil
}

// plays reports whether a guessed episode can be what s plays, by its own
// length: no more of it was played than there is, and the app's length of
// what plays, when it gives one, is about the same (TMDB rounds, apps add a
// recap or credits).
func plays(it model.Item, s *model.Session) bool {
	if it.RuntimeMinutes == 0 || it.RuntimeEstimated {
		return true // nothing to compare with
	}
	length := time.Duration(it.RuntimeMinutes) * time.Minute
	slack := 2*time.Minute + length/5
	if s.Position != nil && *s.Position > length+slack {
		return false
	}
	return s.Length <= 0 || (s.Length >= length-slack && s.Length <= length+slack)
}

// otherSplits are the other ways "title, subtitle" divides at ", ".
func otherSplits(h model.Hint) []model.Hint {
	if h.Subtitle == "" || !strings.Contains(h.Title+h.Subtitle, ", ") {
		return nil
	}
	whole := h.Title + ", " + h.Subtitle
	var out []model.Hint
	for i := 0; ; {
		j := strings.Index(whole[i:], ", ")
		if j < 0 {
			break
		}
		cut := i + j
		if t := whole[:cut]; t != h.Title {
			alt := h
			alt.Title, alt.Subtitle = t, whole[cut+2:]
			out = append(out, alt)
		}
		i = cut + 2
	}
	return out
}

// Dub and subtitle tags, by language: "Madre (Doblado)", "Dark [Dubbed]",
// "Lupin (VF)", "Dark (Dublado)", "進撃の巨人 (吹替版)", "Film - Türkçe Dublaj".
const langWords = `doblad[oa]|doblaje|subtitulad[oa]|español|espanol|latino|castellano|latam|` +
	`dubbed|subtitled|dub|sub|subs|english|dual audio|` +
	`dublad[oa]|legendad[oa]|português|portugues|` +
	`vf|vff|vfq|vo|vost|vostfr|doublée?|sous-titrée?|français|francais|` +
	`synchronisiert|deutsch|omu|ov|doppiato|sottotitolato|italiano|ita|` +
	`nagesynchroniseerd|ondertiteld|lektor|napisy|dubbing|türkçe dublaj|dublaj|altyazılı|` +
	`дубляж|озвучка|субтитры|русский|` +
	`吹替版?|吹き替え版?|字幕版?|日本語吹替|配音版?|国语|國語|粤语|粵語|中字|더빙|자막|` +
	`مدبلج|مترجم|हिंदी|hindi`

// reLangTag is a dub or subtitle tag after a title, in brackets or after a
// dash.
var reLangTag = regexp.MustCompile(`(?i)(?:\s*[\(\[（【](?:` + langWords + `)[\)\]）】]|\s+[-–—|]\s*(?:` + langWords + `))\s*$`)

// reSeasonTail is the season after a show's name, in the languages of
// seasonWords and those that write it otherwise: "The Rings of Power -
// Season 3" (Prime's page title), "Dark: Temporada 2", "Dark 2. Staffel",
// "La casa de papel 3ª temporada", "進撃の巨人 シーズン2", "鬼灭之刃 第2季",
// "오징어 게임 시즌 2". Group 1 is where the name ends.
var reSeasonTail = regexp.MustCompile(`(?i)(\S)\s*[-–—:|,]?\s*(?:` +
	`(?:` + seasonWords + `)\s*\d{1,3}|\d{1,3}\s*(?:ª|a\.?|º|o\.?|\.|st|nd|rd|th|e|ème|re|-я|-й)?\s*(?:` + seasonWords + `)|` +
	`シーズン\s*\d{1,3}|第\s*\d{1,3}\s*[季期部]|시즌\s*\d{1,3}|الموسم\s*\d{1,3}|עונה\s*\d{1,3}|ซีซั่น\s*\d{1,3}|(?:सीज\x{093C}?न|सीजन)\s*\d{1,3})` +
	`\s*[\)\]）]?\s*$`)

// dropLangTag takes dub and subtitle tags and the season off a name; a name
// that is nothing else is kept.
func dropLangTag(s string) string {
	t := foldText(s)
	for {
		u := reLangTag.ReplaceAllString(t, "")
		if m := reSeasonTail.FindStringSubmatchIndex(u); m != nil {
			u = u[:m[3]]
		}
		if u == t {
			break
		}
		t = u
	}
	if t = strings.TrimSpace(t); t == "" {
		return s
	}
	return t
}

// reTitleYear is a title that ends in its year: "Rocketman (2019)".
var reTitleYear = regexp.MustCompile(`^(.+?)\s*\(((?:19|20)\d\d)\)$`)

// reBareYear is a subtitle that is only a year.
var reBareYear = regexp.MustCompile(`^(?:19|20)\d\d$`)

func (id *Identifier) auto(ctx context.Context, userID int64, s *model.Session) (*model.Item, Method, error) {
	h := s.Hint
	title, sub := strings.TrimSpace(h.Title), strings.TrimSpace(h.Subtitle)
	if title == "" {
		return nil, "", nil
	}
	if reBareYear.MatchString(sub) && h.Season == 0 && h.Episode == 0 && !reTitleYear.MatchString(title) {
		// a film's year alone under its name (Plezy): "Title (2026)", not
		// an episode called "2026"
		title, sub = title+" ("+sub+")", ""
	}
	// Names are also asked in the language of the text's alphabet.
	ctx = WithHint(ctx, title+" "+sub)
	season, episode := h.Season, h.Episode
	hasEp := season > 0 || episode > 0
	name, epName := title, ""
	if !hasEp {
		if se, ep, before, after, ok := splitEpisodeRef(title); ok {
			// "Show S01E02 - Name": the show before, the episode's name after;
			// "S02:E21 - Lauren" (Tubi): only the episode's name.
			season, episode, hasEp, epName, name = se, ep, true, after, before
		} else if se, ep, rest, ok := parseEpisodeRef(sub); ok {
			season, episode, hasEp, epName, sub = se, ep, true, title, rest
			name = ""
		}
	}

	// "Madre (Doblado)" (Tubi), "… - Season 3" (Prime): a dub or
	// subtitle tag, or the season, is not the name
	title, sub, name = dropLangTag(title), dropLangTag(sub), dropLangTag(name)

	// 1. Aliases, for every name the device gave.
	if id.Aliases != nil {
		for _, n := range []string{title, sub, name} {
			if n == "" {
				continue
			}
			a, err := id.Aliases.FindAlias(ctx, userID, s.App.ID, n, 0)
			if err != nil {
				return nil, "", err
			}
			if a == nil || a.TMDB == 0 {
				continue
			}
			if a.Kind == model.KindMovie {
				it, err := id.Item(ctx, Movie, a.TMDB, 0, 0)
				if err != nil {
					return nil, "", err
				}
				return &it, ByAlias, nil
			}
			if !hasEp && sub == "" && n == title {
				// The app published only the show's name (Disney+): which
				// episode is unknown, so the one after your last is a guess
				// you confirm.
				return id.guessNext(ctx, userID, a.TMDB)
			}
			return id.episodeOf(ctx, userID, a.TMDB, season, episode, epName, title, ByAlias, true)
		}
	}

	noGuess := id.NoGuessApps
	if noGuess == nil {
		noGuess = DefaultNoGuessApps
	}
	if noGuess[s.App.ID] {
		switch {
		case YouTubeMovieChannels[strings.ToLower(sub)]:
			hasEp, sub = false, "" // YouTube's film store: the title is a film
		case fullFilm(title) != "":
			// a whole film a channel uploads: only its exact name counts
			mv, err := id.Unique(ctx, fullFilm(title), Movie, 0)
			if err != nil || mv == nil {
				return nil, "", err
			}
			it, err := id.Item(ctx, Movie, mv.TMDB, 0, 0)
			if err != nil {
				return nil, "", err
			}
			return &it, ByMatch, nil
		default:
			return nil, "", nil
		}
	}

	// 2. Season and episode known.
	if hasEp {
		for _, n := range []string{name, sub} {
			if n == "" {
				continue
			}
			show, err := id.Unique(ctx, n, Show, 0)
			if err != nil || show == nil {
				if err != nil {
					return nil, "", err
				}
				continue
			}
			return id.episodeOf(ctx, userID, show.TMDB, season, episode, epName, "", ByMatch, true)
		}
		// No show name (Tubi): the show you were watching in this app.
		if id.History != nil && epName != "" {
			prev, err := id.History.RecentShow(ctx, userID, s.App.ID, time.Now().AddDate(0, 0, -30))
			if err != nil {
				return nil, "", err
			}
			if prev != nil && prev.TMDB != 0 {
				se, ep, ok, err := id.numberOrName(ctx, prev.TMDB, season, episode, epName, true)
				if err != nil {
					return nil, "", err
				}
				if ok {
					it, err := id.Item(ctx, Show, prev.TMDB, se, ep)
					if err == nil {
						return &it, ByContinuation, nil
					}
				}
			}
		}
		return nil, "", nil
	}

	// 3. A film by its exact name, and its year when the device says it
	// ("Rocketman (2019)": a browser page's own data).
	// A subtitle that names a show means the title is an episode's name.
	year := 0
	if m := reTitleYear.FindStringSubmatch(title); m != nil {
		title = strings.TrimSpace(m[1])
		year, _ = strconv.Atoi(m[2])
	}
	mv, err := id.Unique(ctx, title, Movie, year)
	if err != nil {
		return nil, "", err
	}
	if mv == nil && year != 0 && len(h.People) > 0 && !hasEp {
		if mv, err = id.byPeople(ctx, h.People, year); err != nil {
			return nil, "", err
		}
	}
	// "Episode 1" over a show's name is a new series' unnamed episode, never
	// the film that happens to be called that.
	if mv != nil && (sub == "" || (!isPlaceholder(title) && id.unknownShow(ctx, sub))) {
		how := ByMatch
		if year == 0 {
			near, err := id.nearOnService(ctx, s, *mv, title)
			if err != nil {
				return nil, "", err
			}
			if near != nil {
				mv, how = near, ByService
			}
		}
		it, err := id.Item(ctx, Movie, mv.TMDB, 0, 0)
		if err != nil {
			return nil, "", err
		}
		return &it, how, nil
	}

	// 4. "Episode name / show".
	if sub != "" {
		show, err := id.Unique(ctx, sub, Show, 0)
		if err != nil {
			return nil, "", err
		}
		if show != nil {
			return id.episodeOf(ctx, userID, show.TMDB, 0, 0, title, title, ByMatch, true)
		}
		// Two shows with that name ("Stalked", 2018 and 2026): the one
		// that has an episode by that name, when only one has.
		if it, err := id.episodeOfNamesake(ctx, sub, title); err != nil || it != nil {
			return it, ByMatch, err
		}
		// No episode name settles it: the one on the app's service ("Infamia",
		// 2026 on HBO Max and 2023 on Netflix).
		show, err = id.namesakeOnService(ctx, s, sub)
		if err != nil {
			return nil, "", err
		}
		if show != nil {
			return id.episodeOf(ctx, userID, show.TMDB, 0, 0, title, title, ByService, true)
		}
	}

	// 5. The one title with those words on the app's own service in your
	// country (localized names TMDB does not list).
	for _, n := range []string{sub, title} {
		if n == "" {
			continue
		}
		t, err := id.onService(ctx, s, n)
		if err != nil {
			return nil, "", err
		}
		if t == nil {
			continue
		}
		if year != 0 && t.Kind == Movie && t.Year != 0 && (t.Year < year-1 || t.Year > year+1) {
			continue // the page said another year: a namesake on the service
		}
		if t.Kind == Movie {
			it, err := id.Item(ctx, Movie, t.TMDB, 0, 0)
			if err != nil {
				return nil, "", err
			}
			return &it, ByService, nil
		}
		if n == sub && title != "" {
			return id.episodeOf(ctx, userID, t.TMDB, 0, 0, title, title, ByService, t.Named(store.NormalizeTitle(sub)))
		}
		// only the show's name: the next episode in order, a guess until
		// you watch it from the start (see deliver's promotion)
		return id.guessNext(ctx, userID, t.TMDB)
	}

	// 6. Only a name, and several films have exactly it ("Hope", 2013 and
	// 2026): the newest is the likeliest, shown as a guess you confirm (a
	// connected Plex account replaces it with the exact one). Plex only:
	// its app publishes nothing but the name, and its library is yours;
	// elsewhere a doubt still waits for you.
	if sub == "" && GuessNewestApps[s.App.ID] {
		films, err := id.named(ctx, title, Movie)
		if err != nil || len(films) < 2 {
			return nil, "", err
		}
		newest := films[0]
		for _, f := range films[1:] {
			if f.Year > newest.Year {
				newest = f
			}
		}
		if newest.Year == 0 {
			return nil, "", nil
		}
		it, err := id.Item(ctx, Movie, newest.TMDB, 0, 0)
		if err != nil {
			return nil, "", err
		}
		return &it, ByNewest, nil
	}
	return nil, "", nil
}

// GuessNewestApps publish a film's name alone, with nothing else to tell
// namesakes apart: there the newest is offered as a guess.
var GuessNewestApps = map[string]bool{"com.plexapp.android": true, "com.edde746.plezy": true}

// episodeOfNamesake is, among the shows called name, the episode called
// epName of the only one that has it; nil when none or several do.
func (id *Identifier) episodeOfNamesake(ctx context.Context, name, epName string) (*model.Item, error) {
	shows, err := id.named(ctx, name, Show)
	if err != nil {
		return nil, err
	}
	var hit *model.Item
	for _, t := range shows {
		s, e, ok, _, err := id.byName(ctx, t.TMDB, epName)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if hit != nil {
			return nil, nil // both have it: ask
		}
		it, err := id.Item(ctx, Show, t.TMDB, s, e)
		if err != nil {
			return nil, err
		}
		hit = &it
	}
	return hit, nil
}

// unknownShow reports that a subtitle names no show at all (so a title that
// is also a film's name is that film, not an episode called like it). Two
// shows with that name still name a show: it is not unknown, only ambiguous.
func (id *Identifier) unknownShow(ctx context.Context, sub string) bool {
	hits, err := id.named(ctx, sub, Show)
	return err == nil && len(hits) == 0
}

// named are the TMDB titles of that kind called n, by any of their names.
// When the search finds titles but none by those names (TMDB has no
// translation in that language: Breaking Bad in Arabic is "Breaking Bad"),
// the first few are checked by their alternative titles and translations,
// where "بريكنغ باد" is.
func (id *Identifier) named(ctx context.Context, n string, k Kind) ([]*Title, error) {
	found, err := id.Catalog.Search(ctx, n)
	if err != nil {
		return nil, err
	}
	want := store.NormalizeTitle(n)
	var hits []*Title
	for i, t := range found {
		if t.Kind == k && t.Named(want) {
			hits = append(hits, &found[i])
		}
	}
	ac, ok := id.Catalog.(AltTitleCatalog)
	if len(hits) > 0 {
		return hits, nil
	}
	checked := 0
	for i, t := range found {
		if !ok || t.Kind != k || checked == 3 {
			continue
		}
		checked++
		alt, err := ac.AltTitles(ctx, k, t.TMDB)
		if err != nil {
			continue
		}
		found[i].AltNames = addNames(found[i].AltNames, alt...)
		if found[i].Named(want) {
			hits = append(hits, &found[i])
		}
	}
	if len(hits) > 0 {
		return hits, nil
	}
	// The same words in another order ("Harder Better Faster Stronger" on
	// CBC Gem is "Harder Better Stronger Faster" on TMDB): only for names of
	// three words or more, and only when one title is so.
	bag := wordBag(want)
	if len(strings.Fields(want)) < 3 {
		return nil, nil
	}
	for i, t := range found {
		if t.Kind == k && (wordBag(store.NormalizeTitle(t.Title)) == bag || wordBag(store.NormalizeTitle(t.OriginalTitle)) == bag) {
			hits = append(hits, &found[i])
		}
	}
	if len(hits) != 1 {
		return nil, nil
	}
	return hits, nil
}

// wordBag is a normalized name's words in order, to compare names whose
// words are the same in another order.
func wordBag(n string) string {
	w := strings.Fields(n)
	sort.Strings(w)
	return strings.Join(w, " ")
}

// Unique is the only TMDB title of that kind called n (by any of its names;
// see named), and, when several share it, whose year is year; nil when
// there is none or still more than one.
func (id *Identifier) Unique(ctx context.Context, n string, k Kind, year int) (*Title, error) {
	hits, err := id.named(ctx, n, k)
	if err != nil {
		return nil, err
	}
	if year != 0 {
		// The year the device said holds even for a single hit: a page in
		// Spanish may name a film by its translation, which TMDB knows as
		// another film's ("Amigos con Derechos (2011)" found only a 2015
		// one). One year off counts when none is exact (festival dates).
		pick := func(off int) []*Title {
			var same []*Title
			for _, h := range hits {
				if h.Year >= year-off && h.Year <= year+off {
					same = append(same, h)
				}
			}
			return same
		}
		if same := pick(0); len(same) > 0 {
			hits = same
		} else {
			hits = pick(1)
		}
		if len(hits) == 0 {
			// "Amigos con Derechos" (2011) is No Strings Attached, which the
			// search lists under its English name: the films of that year
			// it found are checked by their other names
			return id.namedInYear(ctx, n, k, year)
		}
	}
	if len(hits) != 1 {
		return nil, nil // none, or a remake / two shows with that name: ask
	}
	return hits[0], nil
}

// namedInYear is the one title of kind k from year (one year off when none
// is exact) among the first the search finds, that goes by n in another
// language; nil when none or several.
func (id *Identifier) namedInYear(ctx context.Context, n string, k Kind, year int) (*Title, error) {
	ac, ok := id.Catalog.(AltTitleCatalog)
	if !ok {
		return nil, nil
	}
	found, err := id.Catalog.Search(ctx, n)
	if err != nil {
		return nil, err
	}
	want := store.NormalizeTitle(n)
	for off := 0; off <= 1; off++ {
		var hits []*Title
		checked := 0
		for i, t := range found {
			if t.Kind != k || t.Year < year-off || t.Year > year+off || checked == 3 {
				continue
			}
			checked++
			alt, err := ac.AltTitles(ctx, k, t.TMDB)
			if err != nil {
				continue
			}
			found[i].AltNames = addNames(found[i].AltNames, alt...)
			if found[i].Named(want) {
				hits = append(hits, &found[i])
			}
		}
		if len(hits) == 1 {
			return hits[0], nil
		}
		if len(hits) > 1 {
			return nil, nil
		}
	}
	return nil, nil
}

// byPeople is the one film from year (one year off when none is exact)
// that the people a page names made together: its director, then its lead
// actors. A translated title TMDB does not know ("Amor, romance y
// chocolate", 2019, Jonathan Wright) is found by them. Nil when they do not
// point at one film.
func (id *Identifier) byPeople(ctx context.Context, people []string, year int) (*Title, error) {
	pc, ok := id.Catalog.(PeopleCatalog)
	if !ok || year == 0 {
		return nil, nil
	}
	var each [][]Title // the films of the first three people TMDB knows
	for _, p := range people {
		if len(each) == 3 {
			break
		}
		films, err := pc.PersonMovies(ctx, p)
		if err != nil {
			return nil, err
		}
		if films != nil { // nil: no one by that name on TMDB
			each = append(each, films)
		}
	}
	for off := 0; off <= 1 && len(each) > 0; off++ {
		var common map[int]Title
		for _, films := range each {
			mine := map[int]Title{}
			for _, f := range films {
				if f.Year >= year-off && f.Year <= year+off {
					mine[f.TMDB] = f
				}
			}
			if common == nil {
				common = mine
				continue
			}
			for k := range common {
				if _, ok := mine[k]; !ok {
					delete(common, k)
				}
			}
		}
		if len(common) > 1 {
			return nil, nil
		}
		for _, f := range common {
			return &f, nil
		}
	}
	return nil, nil
}

// episodeOf builds the episode of a known show: by number when the device
// gave one (checked against the episode's name when it gave that too), else
// by the episode's name in any language, else the episode after your last
// one, as a guess: no one may list the app's name for it (HBO's "Water" is
// "Agua" everywhere). guess: the show is sure enough for that also when its
// other episodes have names.
func (id *Identifier) episodeOf(ctx context.Context, userID int64, show, season, episode int, epName, fallbackName string, how Method, guess bool) (*model.Item, Method, error) {
	if episode > 0 {
		s, e, ok, err := id.numberOrName(ctx, show, season, episode, epName, false)
		if err != nil || !ok {
			return nil, "", err
		}
		it, err := id.Item(ctx, Show, show, s, e)
		if err != nil {
			return nil, "", err
		}
		return &it, how, nil
	}
	if epName == "" {
		epName = fallbackName
	}
	s, e, found, placeholders, err := id.byName(ctx, show, epName)
	if err != nil {
		return nil, "", err
	}
	if found {
		it, err := id.Item(ctx, Show, show, s, e)
		if err != nil {
			return nil, "", err
		}
		return &it, how, nil
	}
	if it, sure, err := id.byShowAndNumber(ctx, userID, show, epName); err != nil || it != nil {
		if !sure {
			how = ByProgress
		}
		return it, how, err
	}
	// The app called an episode of it so before, and you said which it was.
	if h, ok := id.History.(TitledHistory); ok && epName != "" {
		s, e, guessed, ok, err := h.EpisodeTitled(ctx, userID, show, epName)
		if err != nil {
			return nil, "", err
		}
		if ok {
			it, err := id.Item(ctx, Show, show, s, e)
			if err != nil {
				return nil, "", err
			}
			if guessed {
				how = ByProgress
			}
			return &it, how, nil
		}
	}
	if it, err := id.unlisted(ctx, show, epName); err != nil || it != nil {
		return it, how, err
	}
	if !placeholders {
		s, e, ok, near, err := id.onlyUnnamed(ctx, show, epName)
		if err != nil {
			return nil, "", err
		}
		if near || (!ok && !guess) {
			return nil, "", nil // the name is ambiguous, or not this show's
		}
		if !ok {
			if it, err := id.bySharedWord(ctx, show, epName); err != nil || it != nil {
				return it, ByProgress, err
			}
			return id.guessNextAired(ctx, userID, show)
		}
		it, err := id.Item(ctx, Show, show, s, e)
		if err != nil {
			return nil, "", err
		}
		// Sure only right after your last one: the name may be a named
		// episode's in another language (HBO's "Water" is TMDB's "Agua").
		next, _, err := id.guessNext(ctx, userID, show)
		if err != nil {
			return nil, "", err
		}
		if next == nil || next.Season != s || next.Episode != e {
			how = ByProgress
		}
		return &it, how, nil
	}
	// The show lists no episode names yet: guess the one after your last.
	if it, err := id.bySharedWord(ctx, show, epName); err != nil || it != nil {
		return it, ByProgress, err
	}
	return id.guessNext(ctx, userID, show)
}

// reNumbered is a name that ends in a number: "Love Has Won 02".
var reNumbered = regexp.MustCompile(`(?i)^(.*?[^\d\s])\s*[\s:·|,–—-]\s*(?:(?:` + episodeWords + `)\s*)?(\d{1,3})$`)

// byShowAndNumber reads an episode named as its show with its number after
// (HBO Max: "Love Has Won: The Cult of Mother God 02"); nil when name is not
// that, or the show has no such episode. With the number in several seasons
// it is sure only when it is the one after your last.
func (id *Identifier) byShowAndNumber(ctx context.Context, userID int64, show int, name string) (it *model.Item, sure bool, err error) {
	m := reNumbered.FindStringSubmatch(strings.TrimSpace(name))
	if m == nil {
		return nil, false, nil
	}
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return nil, false, err
	}
	if !t.Named(store.NormalizeTitle(m[1])) {
		return nil, false, nil
	}
	n, _ := strconv.Atoi(m[2])
	var seasons []int
	for _, se := range t.Seasons {
		if se.Number > 0 && n > 0 && n <= se.Episodes {
			seasons = append(seasons, se.Number)
		}
	}
	if len(seasons) == 0 {
		return nil, false, nil
	}
	season, sure := seasons[0], len(seasons) == 1
	if !sure {
		next, _, err := id.guessNext(ctx, userID, show)
		if err != nil {
			return nil, false, err
		}
		if next != nil && slices.Contains(seasons, next.Season) {
			season, sure = next.Season, next.Episode == n
		}
	}
	got, err := id.Item(ctx, Show, show, season, n)
	if err != nil {
		return nil, false, err
	}
	return &got, sure, nil
}

// TitledHistory finds an episode by what the app called it. *store.Store is one.
type TitledHistory interface {
	// EpisodeTitled is the episode of show (TMDB id) a past session with this
	// title was; guessed: it was never confirmed.
	EpisodeTitled(ctx context.Context, userID int64, show int, title string) (season, episode int, guessed, ok bool, err error)
}

// guessNextAired is guessNext when TMDB lists that episode and it is out.
func (id *Identifier) guessNextAired(ctx context.Context, userID int64, show int) (*model.Item, Method, error) {
	it, how, err := id.guessNext(ctx, userID, show)
	if err != nil || it == nil {
		return nil, "", err
	}
	eps, err := id.Catalog.Season(ctx, show, it.Season)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, "", err
	}
	for _, e := range eps {
		if e.Number == it.Episode && e.aired(time.Now()) {
			return it, how, nil
		}
	}
	return nil, "", nil
}

// guessNext is the episode after your last one of show (S1E1 if none), as
// a guess (ByProgress) that waits for you to confirm it.
func (id *Identifier) guessNext(ctx context.Context, userID int64, show int) (*model.Item, Method, error) {
	var err error
	next := model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: show, Season: 1, Episode: 0}}
	if id.History != nil {
		if s, e, ok, err := id.History.LastEpisode(ctx, userID, show); err != nil {
			return nil, "", err
		} else if ok {
			next.Season, next.Episode = s, e
		}
	}
	var it model.Item
	if next.Episode == 0 {
		it, err = id.Item(ctx, Show, show, 1, 1)
	} else {
		it, err = id.Next(ctx, next)
	}
	if err != nil {
		return nil, "", nil
	}
	return &it, ByProgress, nil
}

// numberOrName resolves what an app published as "S03:E02 - Kim". Apps
// number episodes their own way (Tubi's S3E2 "Kim" is S3E3 on TMDB), so the
// name wins when it names one episode: in the app's season first (common
// names like "Ryan" repeat across seasons), then in the whole show. The
// number is trusted alone only with no name to check, or while the show
// lists no names yet. needName: the show itself is a guess (the one last
// watched in the app), so the name must match.
func (id *Identifier) numberOrName(ctx context.Context, show, season, episode int, epName string, needName bool) (int, int, bool, error) {
	want := store.NormalizeTitle(epName)
	if want == "" {
		return season, episode, !needName, nil
	}
	eps, err := id.Catalog.Season(ctx, show, season)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return 0, 0, false, err
	}
	var hits []int
	for _, e := range eps {
		if e.Named(want) {
			hits = append(hits, e.Number)
		}
	}
	if len(hits) == 1 {
		return season, hits[0], true, nil
	}
	// An app may give part of the name: Tubi's S4E5 "Jason" is "Jason & Joy"
	// (2026-12-22). The number and part of the name together are enough.
	near := partlyNamed(eps, want, episode)
	if slices.Contains(near, episode) {
		return season, episode, true, nil
	}
	s, e, found, placeholders, err := id.byName(ctx, show, epName)
	switch {
	case err != nil:
		return 0, 0, false, err
	case found:
		return s, e, true, nil
	case placeholders && !needName:
		return season, episode, true, nil
	case len(near) == 1: // the only one, by a number that is off by one or two
		return season, near[0], true, nil
	}
	return 0, 0, false, nil
}

// partlyNamed are the episodes numbered within two of number that have one
// whole name inside the other ("Jason" / "Jason & Joy").
func partlyNamed(eps []Episode, want string, number int) (out []int) {
	for _, e := range eps {
		if e.Number < number-2 || e.Number > number+2 {
			continue
		}
		if slices.ContainsFunc(e.names(), func(n string) bool {
			return !isPlaceholder(n) && partOfName(want, store.NormalizeTitle(n))
		}) {
			out = append(out, e.Number)
		}
	}
	return out
}

// partOfName says one normalized name's words are all in the other's, with
// one at least that tells it apart.
func partOfName(a, b string) bool {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) > len(wb) {
		wa, wb = wb, wa
	}
	telling := slices.ContainsFunc(wa, func(w string) bool {
		_, err := strconv.Atoi(w)
		return err != nil && len([]rune(w)) >= 3 && !commonWords[w]
	})
	return telling && subsetWords(wa, wb)
}

var commonWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "part": true, "episode": true,
	"season": true, "special": true, "follow": true, "finale": true, "pilot": true, "los": true, "las": true, "del": true, "una": true,
	"con": true, "por": true, "que": true, "parte": true, "episodio": true, "temporada": true, "especial": true}

// byName finds the one episode of a show called name: exactly, or clearly
// closest when apps and TMDB word it differently ("In Your Own Time" / "In
// Your Time"). placeholders: the show lists no episode names yet.
func (id *Identifier) byName(ctx context.Context, show int, name string) (season, episode int, found, placeholders bool, err error) {
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return 0, 0, false, false, err
	}
	want := store.NormalizeTitle(name)
	type ref struct{ s, e int }
	type cand struct {
		ref
		name string
	}
	var named []ref
	var all []cand
	placeholders = true
	for _, se := range t.Seasons {
		if se.Episodes == 0 {
			continue
		}
		eps, err := id.Catalog.Season(ctx, show, se.Number)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return 0, 0, false, false, err
		}
		for _, e := range eps {
			for _, n := range e.names() {
				if !isPlaceholder(n) {
					placeholders = false
					all = append(all, cand{ref{se.Number, e.Number}, store.NormalizeTitle(n)})
				}
			}
			if want != "" && e.Named(want) {
				named = append(named, ref{se.Number, e.Number})
			}
		}
	}
	if len(named) == 0 && want != "" && !isPlaceholder(name) {
		// in any other language TMDB has it in: an app may publish Korean or
		// Spanish whatever yours is
		more, err := id.otherNames(ctx, show, t.Seasons)
		if err != nil {
			return 0, 0, false, false, err
		}
		for _, o := range more {
			n := store.NormalizeTitle(o.name)
			if n == "" || placeholderName(o.name) {
				continue
			}
			all = append(all, cand{ref{o.season, o.episode}, n})
			if r := (ref{o.season, o.episode}); n == want && !slices.Contains(named, r) {
				named = append(named, r)
			}
		}
	}
	if len(named) == 0 && want != "" && len(all) > 0 {
		// best per episode first: its two names (yours, English) are one
		// candidate, not two competing ones
		score := map[ref]float64{}
		for _, c := range all {
			if r := titleSimilarity(want, c.name); r > score[c.ref] {
				score[c.ref] = r
			}
		}
		best, second, at := 0.0, 0.0, ref{}
		for rf, r := range score {
			if r > best {
				best, second, at = r, best, rf
			} else if r > second {
				second = r
			}
		}
		if best >= 0.8 && second < best-0.1 {
			named = append(named, at)
		}
	}
	if len(named) == 1 {
		return named[0].s, named[0].e, true, false, nil
	}
	return 0, 0, false, placeholders, nil
}

// EpisodeNamesCatalog also knows an episode's name in every language. *TMDB is one.
type EpisodeNamesCatalog interface {
	EpisodeNames(ctx context.Context, show, season, episode int) ([]string, error)
}

// maxOtherNames is the most episodes a show may have to look their names up
// in every language: it takes a request for each.
const maxOtherNames = 60

// maxUnnamed is the most episodes without a name on TMDB to ask the other
// sources (TheTVDB, Trakt) for.
const maxUnnamed = 12

type otherName struct {
	season, episode int
	name            string
}

// otherNames are the names of a show's episodes in every language TMDB has,
// and TheTVDB's or Trakt's for those TMDB has no name for; none for a show
// with more than maxOtherNames.
func (id *Identifier) otherNames(ctx context.Context, show int, seasons []Season) ([]otherName, error) {
	nc, ok := id.Catalog.(EpisodeNamesCatalog)
	total := 0
	for _, se := range seasons {
		total += se.Episodes
	}
	if total > maxOtherNames || (!ok && len(id.EpisodeRuntimes) == 0) {
		return nil, nil
	}
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return nil, err
	}
	asked, now := 0, time.Now()
	var out []otherName
	for _, se := range seasons {
		if se.Episodes == 0 {
			continue
		}
		eps, err := id.Catalog.Season(ctx, show, se.Number)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		for _, e := range eps {
			if e.unnamed() && e.aired(now) && asked < maxUnnamed {
				asked++
				f, _ := id.otherFacts(ctx, model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: t.Title,
					TMDB: show, TVDB: t.TVDB, Season: se.Number, Episode: e.Number}}, false)
				out = append(out, otherName{se.Number, e.Number, f.Name})
			}
			if !ok {
				continue
			}
			// one left out could make another look like the only match
			names, err := nc.EpisodeNames(ctx, show, se.Number, e.Number)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			for _, n := range names {
				out = append(out, otherName{se.Number, e.Number, n})
			}
		}
	}
	return out, nil
}

// bySharedWord is the only aired episode with a name, in any language, that
// has a long word of name: names and places stay as they are in a
// translation ("Ockham's Razor", "La navaja de Ockham"). A word of the
// show's own name says nothing. nil when none or several do.
func (id *Identifier) bySharedWord(ctx context.Context, show int, name string) (*model.Item, error) {
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{"episode": true, "episodio": true, "chapter": true, "capitulo": true}
	for _, n := range t.names() {
		for _, w := range longWords(n) {
			skip[w] = true
		}
	}
	words := map[string]bool{}
	for _, w := range longWords(name) {
		words[w] = !skip[w]
	}
	names, err := id.otherNames(ctx, show, t.Seasons)
	if err != nil {
		return nil, err
	}
	aired, now := map[[2]int]bool{}, time.Now()
	for _, se := range t.Seasons {
		if se.Episodes == 0 {
			continue
		}
		eps, err := id.Catalog.Season(ctx, show, se.Number)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		for _, e := range eps {
			aired[[2]int{se.Number, e.Number}] = e.aired(now)
			for _, n := range e.names() {
				names = append(names, otherName{se.Number, e.Number, n})
			}
		}
	}
	var hit [2]int
	for _, o := range names {
		at := [2]int{o.season, o.episode}
		for _, w := range longWords(o.name) {
			if !words[w] || hit == at {
				continue
			}
			if hit != [2]int{} {
				return nil, nil // two episodes have it
			}
			hit = at
		}
	}
	if !aired[hit] {
		return nil, nil
	}
	it, err := id.Item(ctx, Show, show, hit[0], hit[1])
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// maxUnlisted is how many episodes past TMDB's last one are looked for.
const maxUnlisted = 3

// unlisted is the episode called name that TMDB does not list yet and
// another source (TheTVDB, Trakt) does, in the show's last season; nil when
// there is none. The sources may also have two episodes the other way round:
// HBO's "Devious Desires" was TheTVDB's 7th and "Toxic Love" its 8th, with
// TMDB listing only "Toxic Love", as the 7th. The numbers are TMDB's, so the
// one it lacks is the 8th (2026-12-31).
func (id *Identifier) unlisted(ctx context.Context, show int, name string) (*model.Item, error) {
	want := store.NormalizeTitle(name)
	if want == "" || standIn(name) || isPlaceholder(name) || len(id.EpisodeRuntimes) == 0 {
		return nil, nil
	}
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return nil, err
	}
	var last Season
	for _, se := range t.Seasons {
		if se.Number > last.Number && se.Episodes > 0 {
			last = se
		}
	}
	if last.Episodes == 0 {
		return nil, nil
	}
	eps, err := id.Catalog.Season(ctx, show, last.Number)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	for _, e := range eps {
		last.Episodes = max(last.Episodes, e.Number)
	}
	for _, src := range id.EpisodeRuntimes {
		called := func(episode int) string {
			c, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			f, err := src.Get(c, model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: t.Title,
				TMDB: show, TVDB: t.TVDB, Season: last.Number, Episode: episode}})
			if err != nil || standIn(f.Name) {
				return ""
			}
			return store.NormalizeTitle(f.Name)
		}
		for n := last.Episodes + 1; n <= last.Episodes+maxUnlisted; n++ {
			got := called(n)
			if got == "" {
				break
			}
			hit := got == want
			if !hit {
				// the other way round: TMDB has this one under another number,
				// where the source has the one wanted
				at := listedAs(eps, got)
				hit = at > 0 && called(at) == want
			}
			if !hit {
				continue
			}
			it, err := id.Item(ctx, Show, show, last.Number, n)
			if err != nil {
				return nil, err
			}
			it.EpisodeTitle = model.EpisodeName(name)
			return &it, nil
		}
	}
	return nil, nil
}

// listedAs is the number of the episode TMDB calls want, 0 when none.
func listedAs(eps []Episode, want string) int {
	for _, e := range eps {
		if e.Named(want) {
			return e.Number
		}
	}
	return 0
}

// longWords are the words of 5 letters or more in a name, without case or
// accents.
func longWords(name string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(foldText(name), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if w = strings.ToLower(w); len([]rune(w)) >= 5 {
			out = append(out, w)
		}
	}
	return out
}

// onlyUnnamed is the one aired episode of show that TMDB has no name for
// yet, when name is like none of the named ones: HBO calls an episode "The
// Second Shooter" while TMDB still lists it as "Episode 3". near: the name is
// close to a named one, or to several, so it is likely one of those.
func (id *Identifier) onlyUnnamed(ctx context.Context, show int, name string) (season, episode int, ok, near bool, err error) {
	want := store.NormalizeTitle(name)
	if want == "" {
		return 0, 0, false, false, nil
	}
	t, err := id.Catalog.Get(ctx, Show, show)
	if err != nil {
		return 0, 0, false, false, err
	}
	now := time.Now()
	var hits int
	for _, se := range t.Seasons {
		if se.Episodes == 0 || se.Number == 0 { // specials are not "the next one"
			continue
		}
		eps, err := id.Catalog.Season(ctx, show, se.Number)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return 0, 0, false, false, err
		}
		for _, e := range eps {
			for _, n := range e.names() {
				if !isPlaceholder(n) && titleSimilarity(want, store.NormalizeTitle(n)) >= 0.6 {
					return 0, 0, false, true, nil
				}
			}
			if e.unnamed() && e.aired(now) {
				hits++
				season, episode = se.Number, e.Number
			}
		}
	}
	if hits != 1 {
		return 0, 0, false, false, nil
	}
	return season, episode, true, false, nil
}

// titleSimilarity is 1 for equal normalized titles, 0.85 when one title's
// words (two or more) are all in the other, else 1 - edit distance / length.
func titleSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa) >= 2 && len(wb) >= 2 && (subsetWords(wa, wb) || subsetWords(wb, wa)) {
		return 0.85
	}
	ra, rb := []rune(a), []rune(b)
	n := max(len(ra), len(rb))
	if n == 0 {
		return 0
	}
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return 1 - float64(prev[len(rb)])/float64(n)
}

func subsetWords(small, big []string) bool {
	have := map[string]bool{}
	for _, w := range big {
		have[w] = true
	}
	for _, w := range small {
		if !have[w] {
			return false
		}
	}
	return true
}

// EpisodeByNumberOrName is numberOrName for other packages: a service's
// "season 1, episode 6: SIX" checked against TMDB's names for the show.
// Placeholder names ("Episode 6") are left out, so the number decides.
func (id *Identifier) EpisodeByNumberOrName(ctx context.Context, show, season, episode int, epName string) (int, int, bool, error) {
	if isPlaceholder(epName) {
		epName = ""
	}
	return id.numberOrName(ctx, show, season, episode, epName, false)
}

// OnlyOnTMDB: a source with its own list has the episode you watched, by the
// same numbers, and not the next one of that season. No answer is no doubt.
func (id *Identifier) OnlyOnTMDB(ctx context.Context, watched, next model.Item) bool {
	if watched.Season != next.Season {
		return false
	}
	ask := watched
	ask.Season, ask.Episode, ask.EpisodeTitle = next.Season, next.Episode, next.EpisodeTitle
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	missing := false
	for _, src := range id.EpisodeRuntimes {
		if !src.Own {
			continue
		}
		had, err := src.Get(ctx, watched)
		if err != nil || had == (EpisodeFacts{}) {
			continue
		}
		has, err := src.Get(ctx, ask)
		if err != nil {
			continue
		}
		if has != (EpisodeFacts{}) {
			return false
		}
		missing = true
	}
	return missing
}
