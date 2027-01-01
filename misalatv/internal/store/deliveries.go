package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Watch is a closed session with its current items and the kind of device
// it came from (Plex plays are sent as they are; TV sessions only when
// enough was watched).
type Watch struct {
	Session    *model.Session
	DeviceKind string
	Items      []model.Item
	// FollowedByNext: the app went on to the next episode by itself after
	// this one (an autoplay split), so this one was watched to its end.
	FollowedByNext bool
}

// Watches lists closed, shown sessions with items that started after since
// and ended before endedBefore, oldest first.
func (s *Store) Watches(ctx context.Context, since, endedBefore time.Time) ([]Watch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+prefixed("s", sessionCols)+`, d.kind FROM sessions s
		JOIN devices d ON d.id = s.device_id
		WHERE s.state = 'closed' AND s.hidden = '' AND s.user_id = 1 AND s.started_at > ? AND s.ended_at < ?
		AND EXISTS (SELECT 1 FROM items WHERE session_id = s.id AND replaced_at IS NULL)
		ORDER BY s.started_at`, ms(since), ms(endedBefore))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	var out []Watch
	for rows.Next() {
		var kind string
		sess, err := scanSession(scanWith{rows, &kind})
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, Watch{Session: sess, DeviceKind: kind})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	for i := range out {
		its, err := s.Items(ctx, out[i].Session.ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = its
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE auto_next_from = ?)",
			out[i].Session.ID).Scan(&out[i].FollowedByNext); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
	}
	return out, nil
}

// Replaced lists items to take back out of sink ("remove"): replaced by a
// correction, or of a session you hid. With their sessions (for when
// they were watched).
func (s *Store) Replaced(ctx context.Context, sink string) ([]Watch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.session_id, i.id FROM items i
		JOIN deliveries d ON d.item_id = i.id JOIN sessions s ON s.id = i.session_id
		WHERE d.sink = ? AND d.status = 'remove' AND (i.replaced_at IS NOT NULL OR s.hidden = 'ignored')
		ORDER BY i.id`, sink)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	type pair struct{ sid, iid int64 }
	var ps []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.sid, &p.iid); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: %w", err)
		}
		ps = append(ps, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	var out []Watch
	for _, p := range ps {
		sess, err := s.Session(ctx, p.sid)
		if err != nil {
			return nil, err
		}
		it, err := s.item(ctx, p.iid)
		if err != nil {
			return nil, err
		}
		out = append(out, Watch{Session: sess, Items: []model.Item{it}})
	}
	return out, nil
}

// SentElsewhere says whether another viewing you kept, of the same film or
// episode as this item, is in sink's history.
func (s *Store) SentElsewhere(ctx context.Context, itemID int64, sink string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items i
		JOIN items j ON j.id <> i.id AND j.replaced_at IS NULL AND j.kind = i.kind
			AND ((j.tmdb > 0 AND j.tmdb = i.tmdb) OR (j.imdb <> '' AND j.imdb = i.imdb))
			AND COALESCE(j.season, -1) = COALESCE(i.season, -1) AND COALESCE(j.episode, -1) = COALESCE(i.episode, -1)
		JOIN sessions s ON s.id = j.session_id AND s.hidden <> 'ignored'
		JOIN deliveries d ON d.item_id = j.id AND d.sink = ? AND d.status = 'added'
		WHERE i.id = ?)`, sink, itemID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	return ok, nil
}

func (s *Store) item(ctx context.Context, id int64) (model.Item, error) {
	var (
		it                                         model.Item
		kind                                       string
		year, season, episode, tmdb, tvdb, runtime sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, session_id, kind, title, year, season, episode, episode_title,
		tmdb, tvdb, imdb, poster, runtime_min, runtime_estimated FROM items WHERE id = ?`, id).Scan(
		&it.ID, &it.SessionID, &kind, &it.Title, &year, &season, &episode, &it.EpisodeTitle,
		&tmdb, &tvdb, &it.IMDb, &it.Poster, &runtime, &it.RuntimeEstimated)
	if err != nil {
		return it, fmt.Errorf("store: item %d: %w", id, err)
	}
	it.Kind = model.ItemKind(kind)
	it.Year, it.Season, it.Episode = int(year.Int64), int(season.Int64), int(episode.Int64)
	it.TMDB, it.TVDB, it.RuntimeMinutes = int(tmdb.Int64), int(tvdb.Int64), int(runtime.Int64)
	return it, nil
}

// SetDelivery records what a destination said about an item. A failure
// counts an attempt; anything else resets them.
func (s *Store) SetDelivery(ctx context.Context, itemID int64, sink string, st model.DeliveryStatus, msg string, now time.Time) error {
	if err := s.exec(ctx, `UPDATE deliveries SET status = ?, error = ?, updated_at = ?,
		attempts = CASE WHEN ? = 'error' THEN attempts + 1 ELSE 0 END WHERE item_id = ? AND sink = ?`,
		string(st), msg, ms(now), string(st), itemID, sink); err != nil {
		return err
	}
	return s.matchFrom(ctx, itemID, sink, st)
}

// SetDeliveryWaits keeps an item in line for a destination that asked to
// wait or could not be reached: no attempt is counted.
func (s *Store) SetDeliveryWaits(ctx context.Context, itemID int64, sink, msg string, now time.Time) error {
	return s.exec(ctx, `UPDATE deliveries SET status = 'pending', error = ?, attempts = 0, updated_at = ?
		WHERE item_id = ? AND sink = ? AND (status <> 'pending' OR error <> ?)`, msg, ms(now), itemID, sink, msg)
}

// SetDeliveryNote leaves the status as it is and says why it waits.
func (s *Store) SetDeliveryNote(ctx context.Context, itemID int64, sink, msg string, now time.Time) error {
	return s.exec(ctx, "UPDATE deliveries SET error = ?, updated_at = ? WHERE item_id = ? AND sink = ? AND error <> ?",
		msg, ms(now), itemID, sink, msg)
}

// scanWith scans a session row followed by extra columns.
type scanWith struct {
	r     rowScanner
	extra *string
}

func (w scanWith) Scan(dest ...any) error { return w.r.Scan(append(dest, w.extra)...) }

func prefixed(alias, cols string) string {
	out := ""
	for i, c := range splitCols(cols) {
		if i > 0 {
			out += ", "
		}
		out += alias + "." + c
	}
	return out
}

func splitCols(cols string) []string {
	var out []string
	cur := ""
	for _, r := range cols {
		switch r {
		case ',':
			out = append(out, cur)
			cur = ""
		case ' ', '\n', '\t':
		default:
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// SeenShortlyBefore finds an earlier session, ended within window before
// this one started, whose viewing of one of these titles (same movie, or
// same show and episode, by external ID) already reached a destination:
// watching it again that soon is usually the same viewing, so it waits for
// you to confirm it. A start that was never sent does not count.
//
// It counts when sink has that viewing, or when another destination has it
// and enough of it was played there (ratio of the length): a start of a few
// seconds, found on Simkl next to the real viewing, is not a viewing and
// held the real one back from Trakt (2026-12-14).
func (s *Store) SeenShortlyBefore(ctx context.Context, w Watch, sink string, window time.Duration, ratio float64) (*model.Session, error) {
	for _, it := range w.Items {
		if it.TMDB == 0 && it.IMDb == "" {
			continue
		}
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT s.id FROM items i JOIN sessions s ON s.id = i.session_id
			JOIN devices v ON v.id = s.device_id
			WHERE s.id <> ? AND s.user_id = ? AND s.hidden <> 'ignored' AND i.replaced_at IS NULL AND i.kind = ?
			AND EXISTS (SELECT 1 FROM deliveries d WHERE d.item_id = i.id AND d.status = 'added' AND (d.sink = ?
				OR v.kind IN ('plex', 'jellyfin', 'emby') OR COALESCE(i.runtime_min, 0) = 0
				OR MAX(s.played_ms, COALESCE(s.position_ms, 0)) >= ? * i.runtime_min * 60000))
			AND COALESCE(i.season, -1) = ? AND COALESCE(i.episode, -1) = ?
			AND ((i.tmdb IS NOT NULL AND i.tmdb = ?) OR (i.imdb <> '' AND i.imdb = ?))
			AND s.ended_at <= ? AND s.ended_at >= ? ORDER BY s.ended_at DESC LIMIT 1`,
			w.Session.ID, w.Session.UserID, string(it.Kind), sink, ratio, seasonOrNone(it), episodeOrNone(it), it.TMDB, it.IMDb,
			ms(w.Session.StartedAt.Add(time.Minute)), ms(w.Session.StartedAt.Add(-window))).Scan(&id)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		return s.Session(ctx, id)
	}
	return nil, nil
}

func seasonOrNone(it model.Item) int {
	if it.Kind == model.KindMovie {
		return -1
	}
	return it.Season
}

func episodeOrNone(it model.Item) int {
	if it.Kind == model.KindMovie {
		return -1
	}
	return it.Episode
}

// Part is an earlier, unsent session of the same single title.
type Part struct {
	SessionID, ItemID int64
	Position          time.Duration // furthest point; 0 where the TV gives none
	Played            time.Duration
}

// Parts lists the earlier sessions (same app, within window) holding only
// the same title as w, not sent anywhere: an episode picked up again over
// several sessions is one viewing.
func (s *Store) Parts(ctx context.Context, w Watch, window time.Duration) ([]Part, error) {
	if len(w.Items) != 1 {
		return nil, nil
	}
	it := w.Items[0]
	if it.TMDB == 0 && it.IMDb == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, i.id, COALESCE(s.position_ms, 0), s.played_ms FROM sessions s
		JOIN items i ON i.session_id = s.id AND i.replaced_at IS NULL
		WHERE s.id <> ? AND s.user_id = ? AND s.app_id = ? AND s.hidden <> 'ignored' AND s.started_at < ? AND s.started_at > ?
		AND i.kind = ? AND COALESCE(i.season, -1) = ? AND COALESCE(i.episode, -1) = ?
		AND ((i.tmdb IS NOT NULL AND i.tmdb = ?) OR (i.imdb <> '' AND i.imdb = ?))
		AND NOT EXISTS (SELECT 1 FROM deliveries d WHERE d.item_id = i.id AND d.status IN ('added', 'skipped'))
		AND (SELECT COUNT(*) FROM items WHERE session_id = s.id AND replaced_at IS NULL) = 1`,
		w.Session.ID, w.Session.UserID, w.Session.App.ID, ms(w.Session.StartedAt), ms(w.Session.StartedAt.Add(-window)),
		string(it.Kind), seasonOrNone(it), episodeOrNone(it), it.TMDB, it.IMDb)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []Part
	for rows.Next() {
		var p Part
		var pos, played int64
		if err := rows.Scan(&p.SessionID, &p.ItemID, &pos, &played); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		p.Position = time.Duration(pos) * time.Millisecond
		p.Played = time.Duration(played) * time.Millisecond
		out = append(out, p)
	}
	return out, rows.Err()
}

// PartOfSent is the later session, begun within window, whose viewing sink
// already has and which this partial one was the start of (nil = none).
func (s *Store) PartOfSent(ctx context.Context, w Watch, sink string, window time.Duration) (*model.Session, error) {
	if len(w.Items) != 1 || (w.Items[0].TMDB == 0 && w.Items[0].IMDb == "") {
		return nil, nil
	}
	it := w.Items[0]
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT s.id FROM items i JOIN sessions s ON s.id = i.session_id
		JOIN deliveries d ON d.item_id = i.id AND d.sink = ? AND d.status = 'added'
		WHERE s.id <> ? AND s.user_id = ? AND s.app_id = ? AND s.hidden <> 'ignored' AND i.replaced_at IS NULL
		AND s.started_at > ? AND s.started_at < ? AND i.kind = ? AND COALESCE(i.season, -1) = ? AND COALESCE(i.episode, -1) = ?
		AND ((i.tmdb IS NOT NULL AND i.tmdb = ?) OR (i.imdb <> '' AND i.imdb = ?))
		ORDER BY s.started_at LIMIT 1`,
		sink, w.Session.ID, w.Session.UserID, w.Session.App.ID, ms(w.Session.StartedAt), ms(w.Session.StartedAt.Add(window)),
		string(it.Kind), seasonOrNone(it), episodeOrNone(it), it.TMDB, it.IMDb).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	return s.Session(ctx, id)
}

// EnsureDeliveries gives every current item of the sessions started after
// since a pending delivery for each sink it has none for: items recorded
// before a destination was set up (Plex imported first, Trakt added later)
// would otherwise never be checked or sent. It returns how many it added.
func (s *Store) EnsureDeliveries(ctx context.Context, sinks []string, since, now time.Time) (int64, error) {
	var total int64
	for _, sk := range sinks {
		res, err := s.db.ExecContext(ctx, `INSERT INTO deliveries(item_id, sink, status, updated_at)
			SELECT i.id, ?, 'pending', ? FROM items i JOIN sessions s ON s.id = i.session_id
			WHERE i.replaced_at IS NULL AND i.guessed = 0 AND s.user_id = 1 AND s.started_at > ?
			AND NOT EXISTS (SELECT 1 FROM deliveries d WHERE d.item_id = i.id AND d.sink = ?)`,
			sk, ms(now), ms(since), sk)
		if err != nil {
			return total, fmt.Errorf("store: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// ConfirmGuess turns a guessed item into a normal one, to be sent like any
// other (its deliveries come with the next EnsureDeliveries).
func (s *Store) ConfirmGuess(ctx context.Context, itemID int64) error {
	return s.exec(ctx, "UPDATE items SET guessed = 0 WHERE id = ?", itemID)
}

// MarkWatchedLive records that the live scrobble already marked an item as
// watched there: nothing is left to send for it.
func (s *Store) MarkWatchedLive(ctx context.Context, itemID int64, sink string, now time.Time) error {
	if err := s.exec(ctx, `UPDATE deliveries SET status = 'added', error = '', attempts = 0, updated_at = ?
		WHERE item_id = ? AND sink = ? AND status IN ('pending', 'ready', 'error', 'not_found')`,
		ms(now), itemID, sink); err != nil {
		return err
	}
	return s.matchFrom(ctx, itemID, sink, model.Added)
}

// SetRuntime fills in an item's runtime from the player itself (Plex knows
// how long its file is) where none is known or it is only an estimate.
func (s *Store) SetRuntime(ctx context.Context, itemID int64, minutes int) error {
	return s.exec(ctx, `UPDATE items SET runtime_min = ?, runtime_estimated = 0
		WHERE id = ? AND (runtime_min IS NULL OR runtime_min = 0 OR runtime_estimated = 1)`, minutes, itemID)
}

// SetPlayerRuntime is the length the player itself gives (see
// model.Item.PlayerMinutes): it goes before any listed one.
func (s *Store) SetPlayerRuntime(ctx context.Context, itemID int64, minutes int) error {
	return s.exec(ctx, "UPDATE items SET runtime_min = ?, runtime_estimated = 0 WHERE id = ?", minutes, itemID)
}

// SetEpisodeTitle names an episode that had no name.
func (s *Store) SetEpisodeTitle(ctx context.Context, itemID int64, title string) error {
	return s.exec(ctx, `UPDATE items SET episode_title = ? WHERE id = ? AND COALESCE(episode_title, '') = ''`, title, itemID)
}

// FilmMissingRuntime is a film with no length yet and the app it played in.
type FilmMissingRuntime struct {
	Item  model.Item
	AppID string
}

// FilmsMissingRuntime lists identified films of sessions started after
// since that have no length (TMDB has none yet for a film out today).
func (s *Store) FilmsMissingRuntime(ctx context.Context, since time.Time) ([]FilmMissingRuntime, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.tmdb, COALESCE(s.app_id, '') FROM items i
		JOIN sessions s ON s.id = i.session_id
		WHERE i.replaced_at IS NULL AND i.kind = 'movie' AND i.tmdb > 0
		AND (i.runtime_min IS NULL OR i.runtime_min = 0 OR i.runtime_estimated = 1)
		AND s.started_at > ?
		ORDER BY i.id`, ms(since))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []FilmMissingRuntime
	for rows.Next() {
		f := FilmMissingRuntime{Item: model.Item{Identity: model.Identity{Kind: model.KindMovie}}}
		if err := rows.Scan(&f.Item.ID, &f.Item.TMDB, &f.AppID); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// EpisodesMissingFacts lists identified episodes of sessions started after
// since whose length is unknown or only the show's usual one, or that have
// no name.
func (s *Store) EpisodesMissingFacts(ctx context.Context, since time.Time) ([]model.Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.tmdb, COALESCE(i.tvdb, 0), i.season, i.episode,
		COALESCE(i.runtime_min, 0), COALESCE(i.runtime_estimated, 0), COALESCE(i.episode_title, '') FROM items i
		JOIN sessions s ON s.id = i.session_id
		WHERE i.replaced_at IS NULL AND i.kind = 'episode' AND i.tmdb > 0 AND i.season > 0 AND i.episode > 0
		AND (i.runtime_min IS NULL OR i.runtime_min = 0 OR i.runtime_estimated = 1 OR COALESCE(i.episode_title, '') = '')
		AND s.started_at > ?
		ORDER BY i.id`, ms(since))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer rows.Close()
	var out []model.Item
	for rows.Next() {
		it := model.Item{Identity: model.Identity{Kind: model.KindEpisode}}
		if err := rows.Scan(&it.ID, &it.TMDB, &it.TVDB, &it.Season, &it.Episode, &it.RuntimeMinutes, &it.RuntimeEstimated, &it.EpisodeTitle); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
