package netflix

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Apps are the Netflix apps on the devices MiSalaTV listens to.
var Apps = []string{"com.netflix.ninja", "com.netflix.mediaclient", "netflix", "web.netflix"}

// Window is how far a TV session's start may be from when Netflix says the
// title started (the TV notices playback a little later, or the title was
// opened from its page a little earlier).
const Window = 5 * time.Minute

// Pair is a session and the activity entry it was.
type Pair struct {
	Session *model.Session
	Viewed  Viewed
}

// Match pairs unidentified Netflix sessions with activity entries: each
// entry goes to the session that started closest to it, within Window.
// Netflix keeps only the latest viewing of each title, so an earlier
// session of the same title finds no entry and stays for the picker.
func Match(sessions []*model.Session, viewed []Viewed) []Pair {
	used := map[int64]bool{}
	var out []Pair
	for _, v := range viewed {
		var best *model.Session
		bestGap := Window + 1
		for _, s := range sessions {
			if used[s.ID] {
				continue
			}
			gap := s.StartedAt.Sub(v.Started())
			if gap < 0 {
				gap = -gap
			}
			if gap <= Window && gap < bestGap {
				best, bestGap = s, gap
			}
		}
		if best != nil {
			used[best.ID] = true
			out = append(out, Pair{Session: best, Viewed: v})
		}
	}
	return out
}

// Resolve turns an activity entry into an item: Netflix's metadata gives
// the English title, the year and the real season and episode numbers, and
// TMDB the IDs (only an exact, unique match). nil when unsure.
func Resolve(ctx context.Context, c *Client, id *identify.Identifier, v Viewed) (*model.Item, error) {
	if v.Series != 0 {
		md, err := c.Metadata(ctx, v.Series)
		if err != nil {
			return nil, err
		}
		if md.Type != "show" {
			return nil, nil
		}
		name := md.Title
		if name == "" {
			name = v.SeriesTitle
		}
		show, err := id.Unique(ctx, name, identify.Show, md.Year)
		if err != nil || show == nil {
			return nil, err
		}
		for _, s := range md.Seasons {
			for _, e := range s.Episodes {
				if e.ID == v.MovieID {
					sn, en := s.Seq, e.Seq
					if md.HiddenEpisodeNumbers {
						// Netflix hides the numbers of collections and some
						// new shows, whose order may differ from TMDB's: the
						// episode's name decides, or nothing does.
						if e.Title == "" {
							return nil, nil
						}
						var ok bool
						sn, en, ok, err = id.EpisodeByNumberOrName(ctx, show.TMDB, s.Seq, 0, e.Title)
						if err != nil || !ok || en == 0 { // 0: TMDB has no names yet
							return nil, err
						}
					}
					it, err := id.Item(ctx, identify.Show, show.TMDB, sn, en)
					if err != nil {
						return nil, err
					}
					fillRuntime(&it, e.Runtime)
					return &it, nil
				}
			}
		}
		return nil, fmt.Errorf("netflix: episode %d not in %q", v.MovieID, name)
	}
	md, err := c.Metadata(ctx, v.MovieID)
	if err != nil {
		return nil, err
	}
	name := md.Title
	if name == "" {
		name = v.Title
	}
	mv, err := id.Unique(ctx, name, identify.Movie, md.Year)
	if err != nil || mv == nil {
		return nil, err
	}
	it, err := id.Item(ctx, identify.Movie, mv.TMDB, 0, 0)
	if err != nil {
		return nil, err
	}
	fillRuntime(&it, md.Runtime)
	return &it, nil
}

// fillRuntime uses Netflix's own length, the one of what it plays: TMDB's is
// nominal, and brand-new titles (a film out this week) often have none
// there, and without one there is no progress bar, no end time on Discord
// and no live scrobble.
func fillRuntime(it *model.Item, seconds int) {
	if seconds <= 0 {
		return
	}
	if it.RuntimeMinutes > 0 && !it.RuntimeEstimated && it.PlayerMinutes(time.Duration(seconds)*time.Second) == 0 {
		return // far from the listed one: not this title's
	}
	it.RuntimeMinutes, it.RuntimeEstimated = (seconds+30)/60, false
}

// ContinueAfter is how old a session with no entry of its own must be to be
// taken as the newest entry's title. Netflix lists a new title within a few
// minutes (about 4 seen), so by then a new one would have its own entry.
const ContinueAfter = 6 * time.Minute

// Continuations pairs sessions Match left alone with the newest activity
// entry when that entry is from before them (within 6 h) and they are
// ContinueAfter old: Netflix keeps one entry per title, so picking a title up
// again or restarting it adds no new entry, while a new title would have
// its own by then.
func Continuations(sessions []*model.Session, viewed []Viewed, matched []Pair, now time.Time) []Pair {
	if len(viewed) == 0 {
		return nil
	}
	newest := viewed[0]
	for _, v := range viewed {
		if v.DateMS > newest.DateMS {
			newest = v
		}
	}
	used := map[int64]bool{}
	for _, p := range matched {
		used[p.Session.ID] = true
	}
	var out []Pair
	for _, s := range sessions {
		since := s.StartedAt.Sub(newest.Started())
		if used[s.ID] || since <= Window || since > 6*time.Hour || now.Sub(s.StartedAt) < ContinueAfter {
			continue
		}
		out = append(out, Pair{Session: s, Viewed: newest})
	}
	return out
}

// ResumeSlack is how far a session's starting position may be from where
// an earlier session stopped and still be the same title picked up again.
const ResumeSlack = 3 * time.Minute

// ResumeStart is where s started when it looks like a title picked up
// mid-way that Netflix will not list: s starts at least ResumeSlack in (its
// furthest position minus what it played), it is ContinueAfter old, and
// Netflix has no entry from around or after its start. Resuming a title adds
// no entry and does not move its date, so a title picked up hours, weeks or
// months later is invisible to Match and Continuations; the caller finds
// which earlier session stopped there.
func ResumeStart(s *model.Session, viewed []Viewed, now time.Time) (time.Duration, bool) {
	if s.Position == nil || now.Sub(s.StartedAt) < ContinueAfter {
		return 0, false
	}
	if !MidTitle(s) {
		return 0, false // from the beginning: a new title or a rewatch
	}
	start := *s.Position - s.Played
	if s.LivePosition != nil && *s.LivePosition < start-ResumeSlack {
		return 0, false // now before that start: the furthest point was of a title before this one
	}
	for _, v := range viewed {
		if v.Started().After(s.StartedAt.Add(-Window)) {
			return 0, false
		}
	}
	return start, true
}

// MidTitle says whether s started well into its title (its furthest position
// minus what it played is at least ResumeSlack): picked up again, not
// started. Such a session is never taken as the newest entry, which is right
// for a title restarted from the top and wrong after switching titles.
func MidTitle(s *model.Session) bool {
	return s.Position != nil && *s.Position-s.Played >= ResumeSlack
}

var reTitleLink = regexp.MustCompile(`^https?://(?:www\.)?netflix\.com/(?:[a-z]{2}(?:-[a-z]{2})?/)?title/(\d+)`)

// TitleID is the Netflix id in a title's link (TMDB's homepage of a
// Netflix film: https://www.netflix.com/title/81770985), 0 if none.
func TitleID(link string) int64 {
	m := reTitleLink.FindStringSubmatch(strings.ToLower(strings.TrimSpace(link)))
	if m == nil {
		return 0
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	return id
}
