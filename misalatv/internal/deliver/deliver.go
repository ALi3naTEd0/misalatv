// Package deliver sends identified viewings to the destinations (Trakt,
// Simkl) with the same rules the dashboard used: Plex plays always; TV
// sessions once you watched most of the title; always checking first that
// it is not already in your history, so nothing is ever sent twice.
package deliver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/sink/simkl"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Deliverer runs the deliveries.
type Deliverer struct {
	Store *store.Store
	Sinks []sink.Sink
	// ReadOnly only checks: what is already in your history is marked as
	// added, nothing is sent or removed.
	ReadOnly bool
	MinRatio float64 // share of the runtime to send a TV session; 0 = 0.8
	// Live tells whether the scrobbler still follows a session (it has not
	// sent the stop yet): its live destinations wait, so the stop and a send
	// never both add it. Nil: nothing is live.
	Live func(sessionID int64, sink string) bool
	// Rewatch: the same title again within this long after an earlier
	// session is not sent on its own (usually the same viewing, resumed or
	// recorded twice); you confirm a real second viewing. 0 = 24 h.
	Rewatch time.Duration
	Log     *slog.Logger
	Now     func() time.Time

	peekMu sync.Mutex
	peeked map[string]time.Time // item:sink → last look at one not sent on its own
}

// peekEvery is how often an item that is not sent on its own (runtime
// unknown, an estimate…) is looked up there anyway: if it is already in
// your history (the live scrobble, or you marked it), it shows as sent.
const peekEvery = 6 * time.Hour

func (d *Deliverer) peekDue(itemID int64, sinkName string, now time.Time) bool {
	d.peekMu.Lock()
	defer d.peekMu.Unlock()
	if d.peeked == nil {
		d.peeked = map[string]time.Time{}
	}
	k := fmt.Sprintf("%d:%s", itemID, sinkName)
	if t, ok := d.peeked[k]; ok && now.Sub(t) < peekEvery {
		return false
	}
	d.peeked[k] = now
	return true
}

// look is Check for entries that only wait. A title the destination is known
// to have is not asked for again: with everything that waits, that was a
// request each, after every start (Simkl gives 500 a day).
func (d *Deliverer) look(ctx context.Context, sk sink.Sink, entries []sink.Entry) ([]sink.Result, error) {
	pk, ok := sk.(sink.Peeker)
	if !ok {
		return sk.Check(ctx, entries)
	}
	have, err := pk.Peek(ctx, entries)
	if err != nil {
		return nil, err
	}
	var out []sink.Result
	var unknown []sink.Entry
	for _, e := range entries {
		if have[e.Item.ID] {
			out = append(out, sink.Result{ItemID: e.Item.ID, Status: model.Added})
			continue
		}
		m, err := d.Store.Matches(ctx, e.Item.Identity)
		if err != nil {
			return nil, err
		}
		if _, known := m[sk.Name()]; !known {
			unknown = append(unknown, e)
		}
	}
	if len(unknown) == 0 {
		return out, nil
	}
	res, err := sk.Check(ctx, unknown)
	return append(out, res...), err
}

func (d *Deliverer) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// WatchedTimes spreads a session's items over its length: each ends at its
// share of the session (a session may hold several episodes).
func WatchedTimes(w store.Watch) map[int64]int64 {
	s := w.Session
	end := s.LastSeenAt
	if s.EndedAt != nil {
		end = *s.EndedAt
	}
	span := end.Sub(s.StartedAt)
	if span <= 0 {
		span = time.Second
	}
	out := map[int64]int64{}
	n := len(w.Items)
	for k, it := range w.Items {
		out[it.ID] = s.StartedAt.Add(span * time.Duration(k+1) / time.Duration(n)).UnixMilli()
	}
	return out
}

// WatchedInOrder says whether a guessed episode (the next one in order,
// when the app did not say which) was watched as that: one title with a
// real runtime, from the start (the furthest point is no more than 3 min
// past the time played, so nothing was skipped) to 80 %. Binge watching in
// order is what this is; a wrong one is taken back out by correcting it.
func (d *Deliverer) WatchedInOrder(w store.Watch) (model.Item, bool) {
	if len(w.Items) != 1 || !w.Items[0].Guessed || w.Session.Position == nil {
		return model.Item{}, false
	}
	it := w.Items[0]
	if it.Kind != model.KindEpisode { // a guessed film is one of namesakes: watching it says nothing
		return model.Item{}, false
	}
	unknown := it.RuntimeMinutes == 0 || it.RuntimeEstimated
	if unknown && w.FollowedByNext && *w.Session.Position-w.Session.Played <= 3*time.Minute {
		return it, true // from the start until the app went on to the next one
	}
	if it.RuntimeMinutes == 0 || it.RuntimeEstimated {
		return model.Item{}, false
	}
	ratio := d.MinRatio
	if ratio == 0 {
		ratio = 0.8
	}
	runtime := time.Duration(it.RuntimeMinutes) * time.Minute
	pos, played := *w.Session.Position, w.Session.Played
	if pos < time.Duration(float64(runtime)*ratio) || pos-played > 3*time.Minute {
		return model.Item{}, false
	}
	return it, true
}

// Eligible says whether a session is sent on its own, and why not. Plex
// already marked its plays as watched; TV sessions need most of the
// runtime watched (a real runtime, not an estimate).
func (d *Deliverer) Eligible(w store.Watch) (bool, string) {
	for _, it := range w.Items {
		if it.Guessed {
			if it.Kind == model.KindMovie {
				return false, "Guessed among films with the same name: confirm it with Identify to send it"
			}
			return false, "Episode guessed from your progress: confirm it with Identify to send it"
		}
	}
	if w.DeviceKind == "plex" {
		return true, ""
	}
	// No length anywhere, but the app went on to the next episode by
	// itself (the split needs a quarter hour played straight through):
	// this one ended. With a length the share watched decides, as a split
	// can also be another title picked from the menu (Netflix).
	if w.FollowedByNext && len(w.Items) == 1 && w.Items[0].Kind == model.KindEpisode &&
		(w.Items[0].RuntimeMinutes == 0 || w.Items[0].RuntimeEstimated) {
		return true, ""
	}
	var expected time.Duration
	for _, it := range w.Items {
		if it.RuntimeEstimated {
			return false, "Runtime is only an estimate: not sent automatically. Send it if you finished it"
		}
		if it.RuntimeMinutes == 0 {
			return false, "Runtime unknown: not sent automatically"
		}
		expected += time.Duration(it.RuntimeMinutes) * time.Minute
	}
	watched := w.Session.Played
	// With one title and a real position (Android TV) the furthest point is
	// the measure: played time adds up every attempt and rewind. An episode
	// picked up over several sessions is one viewing: its furthest point in
	// any of them counts.
	// Where the TV gives no position, the parts' played time adds up instead
	// (half one evening, the rest a week later).
	switch {
	case w.Session.Position != nil && len(w.Items) == 1 && realPosition(w.DeviceKind):
		watched = *w.Session.Position
		for _, p := range d.parts(w) {
			if p.Position > watched {
				watched = p.Position
			}
		}
	case w.Session.Position != nil:
		if *w.Session.Position > watched {
			watched = *w.Session.Position
		}
	case len(w.Items) == 1:
		for _, p := range d.parts(w) {
			watched += p.Played
		}
	}
	min := d.ratio()
	// Past the title's end without having played it: that place was in
	// something else, on an app that does not say what plays.
	if len(w.Items) == 1 && w.Items[0].PastEnd(watched) && float64(d.playedOf(w)) < min*float64(expected) {
		return false, fmt.Sprintf("The app was at minute %d of a %d min title: something else was playing. Send it if you finished it",
			int(watched.Minutes()), int(expected.Minutes()))
	}
	ratio := float64(watched) / float64(expected)
	if ratio < min {
		// Played for its whole length, but the position says less: some
		// apps publish one that stands still or starts over.
		if played := d.playedOf(w); len(w.Items) == 1 && float64(played) >= min*float64(expected) {
			if w.FollowedByNext && w.Items[0].Kind == model.KindEpisode && float64(w.Session.Played) >= min*float64(expected) {
				return true, "" // and it went on to the next episode by itself
			}
			return false, fmt.Sprintf("Played %d of %d min, but the app only said %d%%: send it if you finished it",
				int(played.Minutes()), int(expected.Minutes()), int(ratio*100))
		}
		return false, fmt.Sprintf("Watched %d%% of the runtime (< %d%%): not sent automatically", int(ratio*100), int(min*100))
	}
	return true, ""
}

func (d *Deliverer) ratio() float64 {
	if d.MinRatio == 0 {
		return 0.8
	}
	return d.MinRatio
}

// playedOf is how long a title was played, over all its parts.
func (d *Deliverer) playedOf(w store.Watch) time.Duration {
	played := w.Session.Played
	for _, p := range d.parts(w) {
		played += p.Played
	}
	return played
}

// PartsWindow is how long after an earlier session a title picked up again
// is still the same viewing: people leave things half-watched for weeks.
const PartsWindow = 120 * 24 * time.Hour

func (d *Deliverer) parts(w store.Watch) []store.Part {
	if d.Store == nil || w.Session == nil {
		return nil
	}
	ps, _ := d.Store.Parts(context.Background(), w, PartsWindow)
	return ps
}

func partNote(whole *model.Session) string {
	return "Part of the viewing sent with the session at " + whole.StartedAt.Local().Format("15:04")
}

// absorbParts marks the earlier partial sessions of a title just sent as
// part of that viewing, never sent on their own.
func (d *Deliverer) absorbParts(ctx context.Context, w store.Watch, sinkName string) {
	if w.Session == nil {
		return
	}
	for _, p := range d.parts(w) {
		d.Store.SetDelivery(ctx, p.ItemID, sinkName, model.Skipped, partNote(w.Session), d.now())
	}
}

// Report counts what a run did, per destination.
type Report map[string]map[model.DeliveryStatus]int

func (r Report) add(sinkName string, st model.DeliveryStatus) {
	if r[sinkName] == nil {
		r[sinkName] = map[model.DeliveryStatus]int{}
	}
	r[sinkName][st]++
}

// Run checks and sends what is due, and takes out what corrections replaced.
func (d *Deliverer) Run(ctx context.Context) (Report, error) {
	now := d.now()
	watches, err := d.Store.Watches(ctx, now.AddDate(0, 0, -60), now.Add(-15*time.Second))
	if err != nil {
		return nil, err
	}
	for _, w := range watches {
		if it, ok := d.WatchedInOrder(w); ok {
			if err := d.Store.ConfirmGuess(ctx, it.ID); err != nil {
				return nil, err
			}
			for i := range w.Items {
				w.Items[i].Guessed = false
			}
			if d.Log != nil {
				d.Log.Info("guessed episode watched from the start: sending it", "session", w.Session.ID,
					"title", it.Title, "season", it.Season, "episode", it.Episode)
			}
		}
	}
	names := make([]string, 0, len(d.Sinks))
	for _, sk := range d.Sinks {
		names = append(names, sk.Name())
	}
	if n, err := d.Store.EnsureDeliveries(ctx, names, now.AddDate(0, 0, -60), now); err != nil {
		return nil, err
	} else if n > 0 && d.Log != nil {
		d.Log.Info("titles waiting for a destination are now checked", "deliveries", n)
	}
	rep := Report{}
	var errs []error
	for _, sk := range d.Sinks {
		if err := d.runSink(ctx, sk, watches, rep); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", sk.Name(), err))
		}
	}
	return rep, errors.Join(errs...)
}

func (d *Deliverer) runSink(ctx context.Context, sk sink.Sink, watches []store.Watch, rep Report) error {
	if d.ReadOnly {
		return d.sendDue(ctx, sk, watches, rep)
	}
	// What has to go goes first, and the sends wait for the next run: a
	// removal takes the nearest play of the title, which would be the real
	// viewing if that had just been sent (S1E4, 2026-12-12). One that fails
	// does not hold the rest.
	done, err := d.takeOut(ctx, sk, rep)
	if done {
		return err
	}
	return errors.Join(err, d.sendDue(ctx, sk, watches, rep))
}

// sendDue checks and sends what is due to one destination.
func (d *Deliverer) sendDue(ctx context.Context, sk sink.Sink, watches []store.Watch, rep Report) error {
	name, now := sk.Name(), d.now()
	var due, peek []sink.Entry
	watchOf := map[int64]store.Watch{}
	rewatch := d.Rewatch
	if rewatch == 0 {
		rewatch = 24 * time.Hour
	}
	for _, w := range watches {
		if d.Live != nil && d.Live(w.Session.ID, name) {
			continue // the scrobbler's stop comes first; Check then finds it
		}
		ok, note := d.Eligible(w)
		if ok {
			prev, err := d.Store.SeenShortlyBefore(ctx, w, name, rewatch, d.ratio())
			if err != nil {
				return err
			}
			if prev != nil {
				ok, note = false, fmt.Sprintf("You already watched this (%s): not sent automatically. Send it if it was a second viewing",
					prev.EndedAt.Local().Format("Jan 2 15:04"))
			}
		}
		times := WatchedTimes(w)
		for _, it := range w.Items {
			del, err := d.Store.DeliveryOf(ctx, it.ID, name)
			if err != nil {
				continue // identified while this destination was not set up
			}
			switch del.Status {
			case model.Pending, model.Ready:
			case model.Failed:
				// earlier versions counted being asked to wait as attempts
				if del.Attempts >= 5 && !strings.Contains(del.Error, " to wait ") {
					continue
				}
			case model.NotFound: // titles get listed later: ask again daily
				if now.Sub(del.UpdatedAt) < 24*time.Hour {
					continue
				}
			default:
				continue
			}
			if !ok && !it.Guessed {
				// the start of a viewing that is there by now, whoever sent it
				// (the live stop, or this)
				whole, err := d.Store.PartOfSent(ctx, w, name, PartsWindow)
				if err != nil {
					return err
				}
				if whole != nil {
					d.Store.SetDelivery(ctx, it.ID, name, model.Skipped, partNote(whole), now)
					continue
				}
			}
			if !ok {
				d.Store.SetDeliveryNote(ctx, it.ID, name, note, now)
				if !it.Guessed && d.peekDue(it.ID, name, now) {
					peek = append(peek, sink.Entry{Item: it, WatchedAt: times[it.ID]})
				}
				continue
			}
			due = append(due, sink.Entry{Item: it, WatchedAt: times[it.ID]})
			watchOf[it.ID] = w
		}
	}
	if len(peek) > 0 { // only a look: what is there already counts as sent
		res, err := d.look(ctx, sk, peek)
		if err != nil {
			return err
		}
		for _, r := range res {
			if r.Status == model.Added {
				d.Store.SetDelivery(ctx, r.ItemID, name, model.Added, "", now)
				rep.add(name, model.Added)
			} else if r.Status == model.Ready { // there, so it can link to it
				d.Store.SetItemMatch(ctx, r.ItemID, name, r.Page)
			}
		}
	}
	var waits error // said once, not per item
	if len(due) > 0 {
		res, err := sk.Check(ctx, due)
		if err != nil {
			return err
		}
		var send []sink.Entry
		for i, r := range res {
			switch {
			case r.Waits:
				d.Store.SetDeliveryWaits(ctx, r.ItemID, name, r.Error, now)
				waits = errors.New(r.Error)
			case r.Status == model.Ready:
				d.Store.SetItemMatch(ctx, r.ItemID, name, r.Page)
				send = append(send, due[i])
				if d.ReadOnly {
					d.Store.SetDelivery(ctx, r.ItemID, name, model.Ready, "", now)
					rep.add(name, model.Ready)
				}
			default:
				d.Store.SetDelivery(ctx, r.ItemID, name, r.Status, r.Error, now)
				rep.add(name, r.Status)
				d.logFailure(name, r)
			}
		}
		if !d.ReadOnly && len(send) > 0 {
			res, err := sk.Push(ctx, send)
			if err != nil {
				return err
			}
			for _, r := range res {
				if r.Waits {
					d.Store.SetDeliveryWaits(ctx, r.ItemID, name, r.Error, d.now())
					waits = errors.New(r.Error)
					continue
				}
				d.Store.SetDelivery(ctx, r.ItemID, name, r.Status, r.Error, d.now())
				rep.add(name, r.Status)
				d.logFailure(name, r)
				if r.Status == model.Added {
					d.absorbParts(ctx, watchOf[r.ItemID], name)
				}
			}
		}
		for i, r := range res { // already in your history counts as sent too
			if r.Status == model.Added {
				d.absorbParts(ctx, watchOf[due[i].Item.ID], name)
			}
		}
	}
	return waits
}

// takeOut removes from sk what corrections replaced and what you hid, and
// says whether it took anything out.
func (d *Deliverer) takeOut(ctx context.Context, sk sink.Sink, rep Report) (bool, error) {
	name := sk.Name()
	replaced, err := d.Store.Replaced(ctx, name)
	if err != nil || len(replaced) == 0 {
		return false, err
	}
	var gone []sink.Entry
	done := false
	om, _ := sk.(sink.OneMarker)
	for _, w := range replaced {
		if om != nil && om.OneMark() {
			// its one mark is also that of a viewing you kept: it stays
			kept, err := d.Store.SentElsewhere(ctx, w.Items[0].ID, name)
			if err != nil {
				return done, err
			}
			if kept {
				if err := d.Store.RemoveDone(ctx, w.Items[0].ID, name, d.now()); err != nil {
					return done, err
				}
				done = true
				rep.add(name, model.Removed)
				continue
			}
		}
		times := WatchedTimes(w)
		gone = append(gone, sink.Entry{Item: w.Items[0], WatchedAt: times[w.Items[0].ID]})
	}
	if len(gone) == 0 {
		return done, nil
	}
	res, err := sk.Remove(ctx, gone)
	if err != nil {
		return done, err
	}
	for _, r := range res {
		if r.Status == model.Removed {
			if err := d.Store.RemoveDone(ctx, r.ItemID, name, d.now()); err != nil {
				return done, err
			}
			done = true
		} else {
			d.Store.SetDeliveryNote(ctx, r.ItemID, name, r.Error, d.now())
		}
		rep.add(name, r.Status)
	}
	return done, nil
}

// Sinks builds the configured destinations; one without credentials is
// left out with a reason.
func Sinks(cfg *config.Config) ([]sink.Sink, []error) {
	var out []sink.Sink
	var errs []error
	for _, name := range cfg.Sinks {
		// MiSalaTV's own sign-in, when you connected it, wins over the
		// Simkl folder below.
		if s, ok, err := ownSink(cfg, name); ok || err != nil {
			if err != nil {
				errs = append(errs, err)
			} else {
				out = append(out, s)
			}
			continue
		}
		switch name {
		case "trakt":
			errs = append(errs, errors.New("trakt: not connected (Settings → Connect, or misalatv connect trakt)"))
		case "simkl":
			s := cfg.Simkl
			if s == nil {
				s = &config.Service{}
			}
			id := s.ClientID
			if id == "" {
				id = cfg.Secret("MISALATV_SIMKL_CLIENT_ID", "SIMKL_CLIENT_ID")
			}
			if id == "" || s.TokenFile == "" {
				errs = append(errs, errors.New("simkl: no client id (SIMKL_CLIENT_ID) or token file"))
				continue
			}
			out = append(out, &simkl.Simkl{ClientID: id, Token: tokenFrom(s.TokenFile, s.RenewCommand)})
		default:
			errs = append(errs, fmt.Errorf("unknown destination %q", name))
		}
	}
	return out, errs
}

// ownSink is a destination signed in from MiSalaTV (Set up → Connect, or
// misalatv login); ok is false when there is no such sign-in.
func ownSink(cfg *config.Config, name string) (sink.Sink, bool, error) {
	dir := cfg.TokenDir()
	t, err := auth.Load(dir, name)
	if err != nil {
		return nil, false, err
	}
	if t == nil {
		return nil, false, nil
	}
	p, _ := auth.New(name, cfg.Secret)
	if p == nil { // the token's own app is enough: no secret is needed
		p = &auth.Provider{Service: name}
	}
	p.ClientID = t.ClientID // requests must name the app that holds the token
	switch name {
	case "trakt":
		return &trakt.Trakt{ClientID: t.ClientID, Token: auth.Source(dir, p)}, true, nil
	case "simkl":
		return &simkl.Simkl{ClientID: t.ClientID, Token: auth.Source(dir, p)}, true, nil
	}
	return nil, false, nil
}

// tokenFrom reads an OAuth token file. MiSalaTV never spends the refresh
// token itself: the token belongs to another app (your
// Simkl setup) and a refresh token is single-use. When the token has
// expired it runs renew, which asks that app to renew it, then reads again.
func tokenFrom(path string, renew []string) func(context.Context) (string, error) {
	var (
		mu   sync.Mutex
		last time.Time // renew at most every 10 minutes
	)
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		tok, expired, err := readToken(path)
		if !expired || len(renew) == 0 || time.Since(last) < 10*time.Minute {
			return tok, err
		}
		last = time.Now()
		rctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		cmd := exec.CommandContext(rctx, renew[0], renew[1:]...)
		cmd.Stdin = nil // never wait on a prompt
		if out, rerr := cmd.CombinedOutput(); rerr != nil {
			slog.Warn("token renew", "cmd", strings.Join(renew, " "), "err", rerr, "out", lastLine(out))
			return tok, err
		}
		slog.Info("token renewed", "file", path, "by", strings.Join(renew, " "))
		tok, _, err = readToken(path)
		return tok, err
	}
}

func readToken(path string) (tok string, expired bool, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	var t struct {
		AccessToken string  `json:"access_token"`
		ExpiresAt   float64 `json:"expires_at"`
		CreatedAt   float64 `json:"created_at"`
		ExpiresIn   float64 `json:"expires_in"`
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return "", false, fmt.Errorf("%s: %w", path, err)
	}
	exp := t.ExpiresAt
	if exp == 0 && t.CreatedAt > 0 && t.ExpiresIn > 0 {
		exp = t.CreatedAt + t.ExpiresIn
	}
	if exp > 0 && float64(time.Now().Unix()) > exp {
		return "", true, fmt.Errorf("token in %s expired; the app that owns it renews it on its next use", path)
	}
	if strings.TrimSpace(t.AccessToken) == "" {
		return "", false, fmt.Errorf("no access_token in %s", path)
	}
	return t.AccessToken, false, nil
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return lines[len(lines)-1]
}

// logFailure keeps why a delivery failed: the stored note is overwritten by
// the retry, and the per-run count says only "error".
func (d *Deliverer) logFailure(to string, r sink.Result) {
	if r.Status == model.Failed && d.Log != nil {
		d.Log.Warn("delivery failed", "to", to, "item", r.ItemID, "err", r.Error)
	}
}

// realPosition says whether a kind of device is Android telling each player's
// own position (over ADB, or by MiSalaTV's app on the TV or phone), or a
// player on this computer, that tells its own.
func realPosition(kind string) bool {
	switch kind {
	case "androidtv", "tvapp", "local", "phoneapp", "player":
		return true
	}
	return false
}
