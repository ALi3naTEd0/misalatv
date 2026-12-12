// Package replay runs automatic identification over your real history and
// says what changed: a matcher rule tried only on made-up titles can take a
// film for an episode ("Episode 1 / Stalked") and send it to Trakt. Each
// session you watched, with what it really was, is a case:
//
//   - WRONG: Auto names something other than what it was. Always a failure.
//   - NEW: Auto names something for a session nobody identified (a YouTube
//     video, a session you hid). A failure until you accept it.
//   - LOST: Auto used to name it right and now asks. A failure until accepted.
//   - better: it used to ask and now names it right. Fine, reported.
//
// The cases and the accepted results live with your data, never in the
// repository: they are your watch history.
package replay

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"

	_ "modernc.org/sqlite"
)

// Case is one session: what the device published and what it really was.
type Case struct {
	Key     string    `json:"key"` // app, start and title: stable across both databases
	App     string    `json:"app"`
	Started time.Time `json:"started"`
	Title   string    `json:"title"`
	Sub     string    `json:"sub,omitempty"`
	Season  int       `json:"season,omitempty"`
	Episode int       `json:"episode,omitempty"`
	// Was is what it really was ("tv:321615:1:1", "movie:603"); "" when
	// nobody identified it, so Auto should not either.
	Was string `json:"was,omitempty"`
	// Ignored: you hid it. Short ones (YouTube) count as unidentified.
	Ignored bool   `json:"ignored,omitempty"`
	From    string `json:"from"` // "misalatv" or "tvpresence"
}

// Ref is the comparable form of an identity.
func Ref(kind model.ItemKind, tmdb, season, episode int) string {
	if kind == model.KindMovie {
		return fmt.Sprintf("movie:%d", tmdb)
	}
	return fmt.Sprintf("tv:%d:%d:%d", tmdb, season, episode)
}

func key(app string, started time.Time, title, sub string) string {
	return fmt.Sprintf("%s|%d|%s|%s", app, started.Unix(), title, sub)
}

// FromMisalatv reads the cases in a MiSalaTV database: sessions whose device
// published a title. A guessed item (an episode not confirmed) is no truth.
// Nor is the title of a session split from another on autoplay while it
// still says the episode before ("… • S1 E1" at the first second of E2):
// the split named it, not its title.
func FromMisalatv(ctx context.Context, path string) ([]Case, error) {
	return read(ctx, path, "misalatv", `SELECT s.app_id, s.started_at, s.hint_title, s.hint_extra,
		COALESCE(s.hint_season, 0), COALESCE(s.hint_episode, 0), s.hidden = 'ignored',
		COALESCE((SELECT i.kind || ':' || COALESCE(i.tmdb, 0) || ':' || COALESCE(i.season, 0) || ':' || COALESCE(i.episode, 0)
			FROM items i WHERE i.session_id = s.id AND i.replaced_at IS NULL AND i.guessed = 0
			ORDER BY COALESCE(i.season, 0), COALESCE(i.episode, 0), i.id LIMIT 1), '')
		FROM sessions s WHERE s.hint_title <> '' AND NOT (s.hint_extra <> '' AND EXISTS (
			SELECT 1 FROM sessions p WHERE p.id = s.auto_next_from
			AND p.hint_title = s.hint_title AND p.hint_extra = s.hint_extra))`, time.UnixMilli)
}

// FromTVPresence reads the retired Python version's history (more months of
// sessions, same apps).
func FromTVPresence(ctx context.Context, path string) ([]Case, error) {
	return read(ctx, path, "tvpresence", `SELECT s.app_id, CAST(s.started_at AS INTEGER), s.hint_title, COALESCE(s.hint_extra, ''),
		COALESCE(s.hint_season, 0), COALESCE(s.hint_episode, 0), COALESCE(s.ignored, 0) <> 0,
		COALESCE((SELECT i.kind || ':' || COALESCE(i.tmdb, 0) || ':' || COALESCE(i.season, 0) || ':' || COALESCE(i.episode, 0)
			FROM items i WHERE i.session_id = s.id ORDER BY COALESCE(i.season, 0), COALESCE(i.episode, 0), i.id LIMIT 1), '')
		FROM sessions s WHERE COALESCE(s.hint_title, '') <> ''`, func(sec int64) time.Time { return time.Unix(sec, 0) })
}

func read(ctx context.Context, path, from, q string, at func(int64) time.Time) ([]Case, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("replay: %s: %w", path, err)
	}
	defer rows.Close()
	var out []Case
	for rows.Next() {
		var c Case
		var started int64
		var was string
		if err := rows.Scan(&c.App, &started, &c.Title, &c.Sub, &c.Season, &c.Episode, &c.Ignored, &was); err != nil {
			return nil, fmt.Errorf("replay: %s: %w", path, err)
		}
		c.Started, c.From = at(started), from
		c.Key = key(c.App, c.Started, c.Title, c.Sub)
		c.Was = parseWas(was)
		out = append(out, c)
	}
	return out, rows.Err()
}

// parseWas turns "episode:321615:1:1" / "movie:603:0:0" into a Ref.
func parseWas(s string) string {
	var kind string
	var tmdb, se, ep int
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 {
		return ""
	}
	kind = parts[0]
	if _, err := fmt.Sscanf(parts[1], "%d:%d:%d", &tmdb, &se, &ep); err != nil || tmdb == 0 {
		return ""
	}
	if kind == "movie" {
		return Ref(model.KindMovie, tmdb, 0, 0)
	}
	return Ref(model.KindEpisode, tmdb, se, ep)
}

// Merge joins case lists: one case per session, the first list wins (the
// MiSalaTV database has your latest corrections), oldest first.
func Merge(lists ...[]Case) []Case {
	seen := map[string]bool{}
	var out []Case
	for _, l := range lists {
		for _, c := range l {
			// The same session in both databases: same app, start within a
			// minute, same title.
			k := fmt.Sprintf("%s|%d|%s", c.App, c.Started.Unix()/60, c.Title)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Case) int { return a.Started.Compare(b.Started) })
	return out
}

// Outcome is what Auto says now about a case: a Ref plus how, or "asks".
type Outcome struct {
	Got string          `json:"got,omitempty"` // "" = asks
	How identify.Method `json:"how,omitempty"`
}

func (o Outcome) String() string {
	if o.Got == "" {
		return "asks"
	}
	return o.Got + " (" + string(o.How) + ")"
}

// Result is one case's verdict.
type Result struct {
	Case    Case
	Now     Outcome
	Before  *Outcome // the accepted outcome, nil for a case never accepted
	Verdict string   // "ok", "WRONG", "NEW", "LOST", "better", "changed", "error"
	Err     error
}

// Failed reports whether the result needs a look before shipping.
func (r Result) Failed() bool {
	switch r.Verdict {
	case "WRONG", "NEW", "LOST", "changed", "error":
		return true
	}
	return false
}

// Run replays every case in order, as Auto would have seen it: without your
// aliases (they would hide what the rules do) and with a history made only of
// the cases before it. baseline is the accepted outcomes by case key.
func Run(ctx context.Context, cat identify.Catalog, region string, cases []Case, baseline map[string]Outcome) []Result {
	h := &history{}
	id := &identify.Identifier{Catalog: cat, Region: region, History: h}
	var out []Result
	for _, c := range cases {
		h.now = c.Started
		s := &model.Session{App: model.App{ID: c.App}, StartedAt: c.Started,
			Hint: model.Hint{Title: c.Title, Subtitle: c.Sub, Season: c.Season, Episode: c.Episode}}
		r := Result{Case: c}
		it, how, err := id.Auto(ctx, 1, s)
		if err != nil {
			r.Verdict, r.Err = "error", err
			out = append(out, r)
			continue
		}
		if it != nil && !how.Guessed() {
			r.Now = Outcome{Got: Ref(it.Kind, it.TMDB, it.Season, it.Episode), How: how}
		} else if it != nil {
			r.Now = Outcome{Got: "guess " + Ref(it.Kind, it.TMDB, it.Season, it.Episode), How: how}
		}
		if b, ok := baseline[c.Key]; ok {
			r.Before = &b
		}
		r.Verdict = verdict(c, r.Now, r.Before)
		out = append(out, r)
		if c.Was != "" {
			h.add(c)
		}
	}
	return out
}

func verdict(c Case, now Outcome, before *Outcome) string {
	guess := strings.HasPrefix(now.Got, "guess ")
	switch {
	case now.Got == "" || guess:
		// Asking (or a guess you confirm) never sends anything wrong.
		if before != nil && before.Got != "" && !strings.HasPrefix(before.Got, "guess ") && before.Got == c.Was {
			return "LOST"
		}
		return "ok"
	case c.Was == "" || c.Ignored:
		if before != nil && before.Got == now.Got {
			return "ok" // accepted: you looked and it is right
		}
		return "NEW"
	case now.Got != c.Was:
		return "WRONG"
	case before == nil || before.Got != now.Got:
		return "better"
	}
	return "ok"
}

// history is what Auto knows of the past at a case: only earlier cases.
type history struct {
	now  time.Time
	past []Case
}

func (h *history) add(c Case) { h.past = append(h.past, c) }

func (h *history) LastEpisode(_ context.Context, _ int64, tmdb int) (int, int, bool, error) {
	bs, be, ok := 0, 0, false
	for _, c := range h.past {
		var id, s, e int
		if _, err := fmt.Sscanf(c.Was, "tv:%d:%d:%d", &id, &s, &e); err != nil || id != tmdb {
			continue
		}
		if !ok || s > bs || (s == bs && e > be) {
			bs, be, ok = s, e, true
		}
	}
	return bs, be, ok, nil
}

func (h *history) RecentShow(_ context.Context, _ int64, appID string, _ time.Time) (*model.Identity, error) {
	since := h.now.AddDate(0, 0, -30) // relative to the case, not to today
	for i := len(h.past) - 1; i >= 0; i-- {
		c := h.past[i]
		if c.App != appID || c.Started.Before(since) {
			continue
		}
		var id, s, e int
		if _, err := fmt.Sscanf(c.Was, "tv:%d:%d:%d", &id, &s, &e); err == nil {
			return &model.Identity{Kind: model.KindEpisode, TMDB: id, Season: s, Episode: e}, nil
		}
	}
	return nil, nil
}

// LoadBaseline reads the accepted outcomes; none yet is an empty set.
func LoadBaseline(path string) (map[string]Outcome, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Outcome{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]Outcome{}
	return m, json.Unmarshal(b, &m)
}

// SaveBaseline accepts these results as they are now.
func SaveBaseline(path string, rs []Result) error {
	m := map[string]Outcome{}
	for _, r := range rs {
		if r.Verdict == "WRONG" || r.Verdict == "error" {
			continue // a wrong match is never accepted: fix it
		}
		m[r.Case.Key] = r.Now
	}
	return writeJSON(path, m)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Summary counts verdicts, in a stable order.
func Summary(rs []Result) string {
	n := map[string]int{}
	for _, r := range rs {
		n[r.Verdict]++
	}
	keys := make([]string, 0, len(n))
	for k := range n {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(a, b) })
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, n[k]))
	}
	return fmt.Sprintf("%d cases: %s", len(rs), strings.Join(parts, ", "))
}
