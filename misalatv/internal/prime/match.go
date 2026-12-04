package prime

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Window is how far past a session's last playback Prime may date what it
// played: Prime dates a title when you stop it (seen 3 s after the box's
// last playback), not when it starts.
const Window = 5 * time.Minute

// Pair is a session and what Prime says played in it, oldest first.
type Pair struct {
	Session *model.Session
	Viewed  []Viewed
}

// Match pairs unidentified Prime sessions with the history: an entry goes
// to the session it falls in, from a little before the session started to
// Window after its last playback. Prime keeps one entry per title (the
// latest viewing), so an earlier viewing of a title watched again later
// finds nothing and stays for the picker.
func Match(sessions []*model.Session, viewed []Viewed, now time.Time) []Pair {
	ss := append([]*model.Session(nil), sessions...)
	sort.Slice(ss, func(i, j int) bool { return ss[i].StartedAt.Before(ss[j].StartedAt) })
	used := map[string]bool{}
	var out []Pair
	for _, s := range ss {
		end := s.LastPlayAt
		if end.IsZero() || end.Before(s.StartedAt) {
			end = s.StartedAt
		}
		if s.EndedAt == nil && now.After(end) {
			end = now // still open: it may still be playing
		}
		var got []Viewed
		for _, v := range viewed {
			k := key(v)
			if used[k] || (v.Kind != "episode" && v.Kind != "movie") {
				continue
			}
			if v.Time.Before(s.StartedAt.Add(-time.Minute)) || v.Time.After(end.Add(Window)) {
				continue
			}
			got = append(got, v)
		}
		if len(got) == 0 {
			continue
		}
		sort.Slice(got, func(i, j int) bool { return got[i].Time.Before(got[j].Time) })
		for _, v := range got {
			used[key(v)] = true
		}
		out = append(out, Pair{Session: s, Viewed: got})
	}
	return out
}

func key(v Viewed) string { return v.Profile + "|" + v.ID + "|" + v.EpisodeID }

var (
	reSeason  = regexp.MustCompile(`(?i)^(.*?)[\s,:\-–—]+(?:season|temporada|saison|staffel|stagione)\s+(\d+)$`)
	reEpisode = regexp.MustCompile(`(?i)^(?:episode|episodio|épisode|folge|ep\.?)\s*(\d+)(?:\s*[:.\-–—]\s*(.*))?$`)
	reYear    = regexp.MustCompile(`^(.*?)\s*\((\d{4})\)$`)
)

// seriesName splits "Show - Season 3" (or "Show, Season 1") into the show
// and the season; a title with no season is season 1.
func seriesName(t string) (string, int) {
	if m := reSeason.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
		n, _ := strconv.Atoi(m[2])
		return strings.TrimSpace(m[1]), n
	}
	return strings.TrimSpace(t), 1
}

// episodeRef reads "Episode 6: SIX" as 6 and "SIX".
func episodeRef(t string) (int, string) {
	if m := reEpisode.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n, strings.TrimSpace(m[2])
	}
	return 0, strings.TrimSpace(t)
}

// movieName splits "The Odyssey (2026)" into the name and the year.
func movieName(t string) (string, int) {
	if m := reYear.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
		y, _ := strconv.Atoi(m[2])
		return m[1], y
	}
	return strings.TrimSpace(t), 0
}

// Resolve turns a history entry into an item with TMDB's IDs: only an
// exact, unique title, and for an episode its number checked against
// TMDB's name for it. nil when unsure.
func Resolve(ctx context.Context, id *identify.Identifier, v Viewed) (*model.Item, error) {
	if v.Kind == "movie" {
		name, year := movieName(v.Title)
		mv, err := id.Unique(ctx, name, identify.Movie, year)
		if err != nil || mv == nil {
			return nil, err
		}
		it, err := id.Item(ctx, identify.Movie, mv.TMDB, 0, 0)
		return &it, err
	}
	name, season := seriesName(v.Title)
	num, epName := episodeRef(v.EpisodeTitle)
	show, err := id.Unique(ctx, name, identify.Show, 0)
	if err != nil || show == nil {
		return nil, err
	}
	if num == 0 && epName == "" {
		return nil, nil
	}
	s, e, ok, err := id.EpisodeByNumberOrName(ctx, show.TMDB, season, num, epName)
	if err != nil || !ok || e == 0 {
		return nil, err
	}
	it, err := id.Item(ctx, identify.Show, show.TMDB, s, e)
	return &it, err
}
