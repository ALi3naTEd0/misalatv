// Package release reads what a video file is from its name: "Heat.1995.
// 1080p.BluRay.x264-GRP.mkv" is Heat (1995), "Dark/Temporada 2/03.mkv" is
// Dark, season 2, episode 3. It only cleans and splits: whether such a title
// exists is for identify to say.
package release

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Name is what a file's name says.
type Name struct {
	Title string // the film, or the show
	// Tries are the names to look for, likeliest first: Title and other
	// readings of it ("Wonder Woman 1984" when 1984 was taken for the year,
	// each side of an AKA).
	Tries   []string
	Year    int    // 0 if it does not say
	Season  int    // 0 with an Episode: numbered through, as anime is
	Episode int    // 0 for a film
	Special bool   // season 0, said so ("S00E02")
	Called  string // the episode's own name, "" if the file does not say it
	// Release: it is written as films and episodes are (an episode number,
	// or a year and a quality), so it is one even if nobody lists it.
	Release bool
}

// Hint is the name as a device would publish it: "Heat (1995)", "Dark S02E03".
func (n Name) Hint() string {
	switch {
	case n.Episode > 0 && (n.Season > 0 || n.Special):
		return strings.TrimSpace(fmt.Sprintf("%s S%02dE%02d", n.Title, n.Season, n.Episode))
	case n.Episode > 0:
		return strings.TrimSpace(fmt.Sprintf("%s E%02d", n.Title, n.Episode))
	case n.Year > 0:
		return fmt.Sprintf("%s (%d)", n.Title, n.Year)
	}
	return n.Title
}

var videoExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("mkv mp4 m4v avi mov wmv mpg mpeg m2ts mts ts webm flv ogm ogv vob divx rmvb asf 3gp iso") {
		videoExt["."+e] = true
	}
}

// IsVideo says whether a file is a video, by its extension.
func IsVideo(file string) bool { return videoExt[strings.ToLower(path.Ext(file))] }

var (
	reSite    = regexp.MustCompile(`(?i)^\s*(?:\[\s*)?(?:www\.)?[\w-]+\.(?:com|org|net|to|mx|tv|cc|info|me|re|io)\s*(?:\]\s*[-–]?|[-–]\s)\s*`)
	reGroup   = regexp.MustCompile(`^\s*[\[【]([^\]】]*)[\]】]\s*`)
	reBracket = regexp.MustCompile(`[\[【{][^\]】}]*[\]】}]`)
	reParen   = regexp.MustCompile(`\(([^)]*)\)`)
	reYear    = regexp.MustCompile(`^(?:19|20)\d\d$`)
	reParYear = regexp.MustCompile(`\(\s*((?:19|20)\d\d)\s*\)`)
	reSource  = regexp.MustCompile(`^(?:[A-Z]{2,6}|ALL4|NF|WEB|Hulu|iP)$`) // "HULU", "AMZN", "PROPER"
	reLead    = regexp.MustCompile(`^\d{1,2}\s+[-–]\s+`)                   // "3 - The Godfather", in order
	reTail    = regexp.MustCompile(`(?i)\s+s(?:eason\s*)?(\d{1,2})$`)

	// Season and episode, both; groups 1 and 2.
	reBoth = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])s(\d{1,2})[\s.\-_:]*e[p]?[\s.]*(\d{1,3})`),
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])t(\d{1,2})[\s.\-_:]*e[p]?[\s.]*(\d{1,3})`),
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(\d{1,2})x(\d{2,3})(?:$|[^\pL\pN])`),
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:season|temporada|temp|saison|staffel|stagione|sezon)\s*(\d{1,2})[\s,\-–]*(?:episode|episodio|episódio|épisode|cap[ií]tulo|cap|ep|folge|puntata|bölüm)\s*(\d{1,3})`),
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])cap\s?(\d{1,2})(\d{2})(?:$|[^\pL\pN])`), // Cap.102
	}
	// The episode alone; group 1.
	reOnly = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(?:episode|episodio|episódio|épisode|cap[ií]tulo|cap|ep|folge|puntata|bölüm)\s*(\d{1,3})(?:$|[^\pL\pN])`),
		regexp.MustCompile(`(?i)(?:^|[^\pL\pN])e(\d{2,3})(?:$|[^\pL\pN])`),
		regexp.MustCompile(`第\s*(\d{1,3})\s*[話话集]`),
	}
	reAnime  = regexp.MustCompile(`(?i)\s[-–]\s(\d{1,3})(?:v\d)?\s*(?:$|[-–(]|end$)`)
	reNumber = regexp.MustCompile(`^\s*(\d{1,3})(?:\s*[-–]\s*.*|\s*)$`) // "03", "03 - Name", inside a season's folder
	reSeason = regexp.MustCompile(`(?i)^(?:(.*?)[\s\-–]+)?(?:season|temporada|temp|saison|staffel|stagione|sezon|s|t)\s*(\d{1,2})$`)
	reAKA    = regexp.MustCompile(`(?i)\s+a\.?k\.?a\.?\s+`)
)

// tags end a title: from the first one on, a name is about the file.
var tags = words(`480p 540p 576p 720p 1080p 1080i 2160p 4320p 4k uhd bluray blu-ray bdrip brrip bdremux remux dvdrip dvdscr dvd5 dvd9
	webrip web-rip web-dl webdl hdtv hdrip hdcam camrip telesync pdtv x264 x265 h264 h265 hevc avc xvid divx av1 10bit 8bit hdr hdr10 hdr10+ dolby
	aac ac3 eac3 dts dts-hd ddp5 dd5 ddp truehd atmos proper repack internal limited unrated remastered theatrical multisubs amzn nf dsnp hmax atvp microhd hdlight`)

// languages follow a title only before a tag: "Coco LATINO 1080p".
var languages = words(`spanish español espanol latino castellano english ingles french vostfr truefrench german italian ita multi dual audio dubbed subbed
	doblado subt subtitulos completos castellano-completos subtitulado sub subs vose vos lat eng esp web hd extended uncut directors director's cut edition imax and`)

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// Parse reads a file's path (or address). The folders around it count when
// the file's own name does not say enough.
func Parse(file string) Name {
	file = norm.NFC.String(strings.ReplaceAll(file, `\`, "/"))
	base := path.Base(file)
	if ext := path.Ext(base); videoExt[strings.ToLower(ext)] {
		base = strings.TrimSuffix(base, ext)
	}
	var dirs []string // nearest first
	for d := path.Dir(file); len(dirs) < 2 && d != "." && d != "/" && d != ""; d = path.Dir(d) {
		dirs = append(dirs, path.Base(d))
	}
	n := parse(base)
	if len(dirs) == 0 {
		return n
	}

	// "Dark/Temporada 2/03 - Name.mkv", "Dark S2/Episode 3.mkv", "Dark/S02E03.mkv"
	show, season, inSeason := seasonFolder(dirs)
	if inSeason && n.Episode == 0 {
		if m := reNumber.FindStringSubmatch(clean(base)); m != nil {
			n = Name{Release: true}
			n.Episode, _ = strconv.Atoi(m[1])
		}
	}
	if n.Episode > 0 {
		if inSeason && n.Season == 0 {
			n.Season = season
		}
		if n.Title == "" {
			if !inSeason {
				show = parse(dirs[0])
			}
			n.Title, n.Tries, n.Year = show.Title, show.Tries, show.Year
			n.Release = n.Title != ""
		}
		return n
	}

	// A release's folder is often the tidier name ("Heat.1995.1080p-GRP/
	// heat-1080p.mkv"), when it is about the same thing: "Movies 2024" is not.
	if d := parse(dirs[0]); (d.Year > 0 || d.Episode > 0) && (d.Release || sameWords(d.Title, n.Title)) && (n.Year == 0 || d.Release) {
		return d
	}
	return n
}

// seasonFolder reads the folder a season is in, and its show's.
func seasonFolder(dirs []string) (show Name, season int, ok bool) {
	m := reSeason.FindStringSubmatch(clean(dirs[0]))
	if m == nil {
		return Name{}, 0, false
	}
	season, _ = strconv.Atoi(m[2])
	if m[1] != "" {
		return parse(m[1]), season, true
	}
	if len(dirs) > 1 {
		return parse(dirs[1]), season, true
	}
	return Name{}, season, true
}

// clean makes a name's separators spaces and drops what is in brackets.
func clean(s string) string {
	s = reBracket.ReplaceAllString(s, " ")
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func parse(s string) Name {
	s = reSite.ReplaceAllString(s, "")
	group := reGroup.FindStringSubmatch(s)
	rest := s
	if group != nil {
		rest = s[len(group[0]):]
	}
	if clean(rest) == "" {
		rest = strings.Trim(s, "[]【】 ") // a name all in brackets
	}
	s = clean(rest)

	var n Name
	cut, after := -1, 0
	for _, re := range reBoth {
		if m := re.FindStringSubmatchIndex(s); m != nil {
			n.Season, _ = strconv.Atoi(s[m[2]:m[3]])
			n.Episode, _ = strconv.Atoi(s[m[4]:m[5]])
			n.Special = n.Season == 0
			cut, after = m[0], m[5]
			break
		}
	}
	if cut < 0 {
		only := reOnly
		if group != nil {
			only = append(slices.Clone(reOnly), reAnime) // "[Group] Show - 07 [1080p]"
		}
		for _, re := range only {
			if m := re.FindStringSubmatchIndex(s); m != nil {
				n.Episode, _ = strconv.Atoi(s[m[2]:m[3]])
				cut, after = m[0], m[3]
				break
			}
		}
	}
	if n.Episode > 0 {
		t := strings.Trim(s[:cut], " -–—:,(")
		if m := reTail.FindStringSubmatch(t); m != nil && n.Season == 0 {
			n.Season, _ = strconv.Atoi(m[1])
			t = strings.TrimSpace(t[:len(t)-len(m[0])])
		}
		n.title(t)
		n.Called = called(s[after:])
		n.Release = n.Title != ""
		return n
	}
	n.Season = 0
	n.title(s)
	return n
}

// called is an episode's own name, in what follows its number: up to the
// first word about the file.
func called(s string) string {
	s, _, _ = strings.Cut(s, "(")
	w := strings.Fields(s)
	for i, x := range w {
		if isTag(x) || reSource.MatchString(x) {
			w = w[:i]
			break
		}
	}
	return tidy(strings.Join(w, " "))
}

// title fills the title and year from the text that holds them.
func (n *Name) title(s string) {
	tagged := false
	// "(2019)" says the year for sure; other brackets are about the file,
	// but for those a title starts with: "(500) Days of Summer".
	if m := reParYear.FindStringSubmatchIndex(s); m != nil && strings.TrimSpace(s[:m[0]]) != "" {
		n.Year, _ = strconv.Atoi(s[m[2]:m[3]])
		tagged = hasTag(s[m[1]:])
		s = s[:m[0]]
	}
	for _, m := range reParen.FindAllStringSubmatch(s, -1) {
		if hasTag(m[1]) || languages[strings.ToLower(strings.TrimSpace(m[1]))] {
			s = strings.Replace(s, m[0], " ", 1)
			tagged = true
		}
	}
	w := strings.Fields(s)
	end := len(w)
	group := false // "…x264-GRP": the group is at the end
	for i, x := range w {
		if i > 0 && isTag(x) {
			end, tagged = i, true
			last := w[len(w)-1]
			g := strings.LastIndex(last, "-")
			group = g > 0 && !tags[strings.ToLower(last)]
			break
		}
	}
	bare := ""
	if n.Year == 0 {
		for i := end - 1; i > 0; i-- { // the last: "Blade Runner 2049 2017"
			y := strings.Trim(w[i], "(),-")
			if v, _ := strconv.Atoi(y); reYear.MatchString(y) && v <= time.Now().Year()+1 {
				n.Year = v
				if n.Episode == 0 && i == end-1 {
					bare = strings.Join(w[:end], " ")
				}
				end = i
				break
			}
		}
	}
	for tagged && end > 1 && languages[strings.ToLower(w[end-1])] {
		end--
	}
	w = w[:end]
	whole := tidy(strings.Join(w, " "))
	n.Title = whole
	// "blow-heat 1995 1080p": a group before the title, only when none is
	// after ("spider-man 2002 1080p x264-GRP").
	if g, rest, ok := strings.Cut(whole, "-"); ok && !group && tagged && n.Episode == 0 && len(g) > 0 && len(g) <= 8 &&
		strings.ToLower(g) == g && rest != "" && !strings.HasPrefix(rest, " ") && !strings.Contains(g, " ") {
		n.Title = rest
	}
	add := func(t string) {
		if t = tidy(t); t != "" && !slices.Contains(n.Tries, t) {
			n.Tries = append(n.Tries, t)
		}
	}
	add(whole)
	add(n.Title)
	if parts := reAKA.Split(whole, -1); len(parts) > 1 {
		n.Title = tidy(parts[0])
		for _, p := range parts {
			add(p)
		}
	}
	if a, art, ok := strings.Cut(whole, ", "); ok && slices.Contains([]string{"the", "a", "an", "el", "la", "los", "las", "le", "les"}, strings.ToLower(art)) {
		n.Title = art + " " + a // "Matrix, The"
		add(n.Title)
	}
	if bare != "" {
		add(bare)
	}
	// Looser readings, that something else must confirm.
	add(reLead.ReplaceAllString(whole, ""))
	head, _, _ := strings.Cut(strings.NewReplacer("｜", "|", "(", "|").Replace(whole), "|")
	add(head)
	if !tagged {
		w := strings.Fields(head)
		for len(w) > 1 && strings.ToUpper(head) != head { // "Muy lejos Castellano", "Knowing Nothing HHD"
			last := w[len(w)-1]
			if !languages[strings.ToLower(last)] && !reSource.MatchString(last) {
				break
			}
			w = w[:len(w)-1]
			add(strings.Join(w, " "))
		}
	}
	n.Release = n.Release || (n.Year > 0 && tagged)
}

func tidy(s string) string {
	return strings.Trim(strings.Join(strings.Fields(s), " "), " -–—:,")
}

func isTag(w string) bool {
	w = strings.ToLower(strings.Trim(w, "()[],"))
	if tags[w] {
		return true
	}
	a, _, ok := strings.Cut(w, "-") // "x264-GRP"
	return ok && tags[a]
}

func hasTag(s string) bool { return slices.ContainsFunc(strings.Fields(s), isTag) }

// sameWords: a short file name shares a word with its folder's title.
func sameWords(folder, file string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	in := split(folder)
	for _, w := range split(file) {
		if len(w) > 2 && slices.Contains(in, w) {
			return true
		}
	}
	return false
}
