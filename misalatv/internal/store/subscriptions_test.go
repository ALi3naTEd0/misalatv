package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestSubscriptionsAndSettings(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	if err := s.SetSubscription(ctx, LocalUserID, "netflix", &Subscription{PriceCents: 29900, Currency: "MXN", Period: "month"}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSubscription(ctx, LocalUserID, "hbomax", &Subscription{PriceCents: 100, Currency: "mxn", Period: "month"}, now); err == nil {
		t.Error("lower-case currency accepted")
	}
	subs, _ := s.Subscriptions(ctx, LocalUserID)
	if subs["netflix"].PriceCents != 29900 || len(subs) != 1 {
		t.Errorf("%+v", subs)
	}
	s.SetSubscription(ctx, LocalUserID, "netflix", nil, now)
	if subs, _ = s.Subscriptions(ctx, LocalUserID); len(subs) != 0 {
		t.Errorf("not removed: %+v", subs)
	}
	if v, _ := s.Setting(ctx, LocalUserID, "currency", "MXN"); v != "MXN" {
		t.Errorf("default %q", v)
	}
	s.SetSetting(ctx, LocalUserID, "currency", "USD")
	if v, _ := s.Setting(ctx, LocalUserID, "currency", "MXN"); v != "USD" {
		t.Errorf("saved %q", v)
	}
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "")
	sess, _ := s.StartSession(ctx, dev, model.App{ID: "x"}, "", now)
	if err := s.SetHidden(ctx, sess.ID, model.Ignored, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Session(ctx, sess.ID); got.Hidden != model.Ignored {
		t.Errorf("hidden %q", got.Hidden)
	}
	if err := s.SetHidden(ctx, 999, model.Shown, time.Now()); err != ErrNoSession {
		t.Errorf("missing: %v", err)
	}
}

func TestSplitNextAtMovesTheTimeSince(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t0 := time.Date(2026, 11, 26, 20, 27, 0, 0, time.UTC)
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "")
	sess, _ := s.StartSession(ctx, dev, model.App{ID: "com.netflix.ninja"}, "", t0)
	s.Touch(ctx, sess.ID, t0.Add(41*time.Minute), 41*time.Minute, true)
	next := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Sins of Our Mother", TMDB: 1, Season: 1, Episode: 3}}
	// the new title started at 21:03; Netflix listed it at 21:08
	ns, err := s.SplitNextAt(ctx, sess.ID, next, nil, t0.Add(36*time.Minute), t0.Add(41*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	old, _ := s.Session(ctx, sess.ID)
	if !old.EndedAt.Equal(t0.Add(36*time.Minute)) || old.Played != 36*time.Minute {
		t.Errorf("old: ended %v played %v", old.EndedAt, old.Played)
	}
	if !ns.StartedAt.Equal(t0.Add(36*time.Minute)) || ns.Played != 5*time.Minute || !ns.Open {
		t.Errorf("new: started %v played %v open %v", ns.StartedAt, ns.Played, ns.Open)
	}
}

func TestEnsureDeliveriesForTitlesFromBeforeASink(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "plex", "Plex", "")
	sess, _ := s.StartSession(ctx, dev, model.App{ID: "plex"}, "", now.Add(-48*time.Hour))
	it := model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "Listen", TMDB: 9}}
	s.Identify(ctx, sess.ID, []model.Item{it}, nil, now) // recorded with no destinations
	n, err := s.EnsureDeliveries(ctx, []string{"trakt", "simkl"}, now.AddDate(0, 0, -60), now)
	if err != nil || n != 2 {
		t.Fatalf("added %d, %v", n, err)
	}
	items, _ := s.Items(ctx, sess.ID)
	if d, err := s.DeliveryOf(ctx, items[0].ID, "trakt"); err != nil || d.Status != model.Pending {
		t.Errorf("%+v %v", d, err)
	}
	if n, _ := s.EnsureDeliveries(ctx, []string{"trakt", "simkl"}, now.AddDate(0, 0, -60), now); n != 0 {
		t.Errorf("added again: %d", n)
	}
}

func TestGuessesStayUnsentUntilConfirmed(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "")
	sess, _ := s.StartSession(ctx, dev, model.App{ID: "com.disney.disneyplus"}, "", now.Add(-time.Hour))
	guess := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Get Huge", TMDB: 340053, Season: 1, Episode: 2}, Guessed: true}
	s.Identify(ctx, sess.ID, []model.Item{guess}, []string{"trakt"}, now)
	if n, _ := s.EnsureDeliveries(ctx, []string{"trakt"}, now.AddDate(0, 0, -60), now); n != 0 {
		t.Errorf("a guess got %d deliveries", n)
	}
	items, _ := s.Items(ctx, sess.ID)
	if len(items) != 1 || !items[0].Guessed {
		t.Fatalf("%+v", items)
	}
	// you confirm it: the same title identified by you
	guess.Guessed = false
	s.Identify(ctx, sess.ID, []model.Item{guess}, []string{"trakt"}, now)
	items, _ = s.Items(ctx, sess.ID)
	if items[0].Guessed {
		t.Error("still a guess after confirming")
	}
	if n, _ := s.EnsureDeliveries(ctx, []string{"trakt"}, now.AddDate(0, 0, -60), now); n != 1 {
		t.Errorf("confirmed item got %d deliveries", n)
	}
}

// Hiding a session takes back out what reached Trakt or Simkl, and showing
// it again sends it again. "Not mine" on an episode hides the show's later
// episodes, until you show one again.
func TestHideRetractsAndNotMineLearns(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	now := time.Now()
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "")
	ep := func(n int) *model.Session {
		sess, _ := s.StartSession(ctx, dev, model.App{ID: "com.tubitv"}, "", now.Add(time.Duration(n)*time.Hour))
		it := model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 55, Title: "Kids Show", Season: 1, Episode: n}}
		if err := s.Identify(ctx, sess.ID, []model.Item{it}, []string{"trakt", "simkl"}, now); err != nil {
			t.Fatal(err)
		}
		return sess
	}
	status := func(id int64) map[string]model.DeliveryStatus {
		its, _ := s.Items(ctx, id)
		ds, _ := s.Deliveries(ctx, its[0].ID)
		out := map[string]model.DeliveryStatus{}
		for _, d := range ds {
			out[d.Sink] = d.Status
		}
		return out
	}
	a := ep(1)
	its, _ := s.Items(ctx, a.ID)
	s.SetDelivery(ctx, its[0].ID, "trakt", model.Added, "", now)

	if _, err := s.NotMineShows(ctx, a.ID, now); err != nil {
		t.Fatal(err)
	}
	if st := status(a.ID); st["trakt"] != model.Remove || st["simkl"] != model.Remove {
		t.Fatalf("not retracted: %v", st)
	}
	if w, _ := s.Replaced(ctx, "trakt"); len(w) != 1 || w[0].Session.ID != a.ID {
		t.Fatalf("not queued for removal: %+v", w)
	}
	// the next episode hides itself
	b := ep(2)
	if got, _ := s.Session(ctx, b.ID); got.Hidden != model.Ignored {
		t.Fatalf("next episode shown: %q", got.Hidden)
	}
	// shown again: sent again, and the show is yours
	if err := s.SetHidden(ctx, a.ID, model.Shown, now); err != nil {
		t.Fatal(err)
	}
	if st := status(a.ID); st["trakt"] != model.Pending {
		t.Fatalf("not sent again: %v", st)
	}
	if c := ep(3); func() model.Hidden { g, _ := s.Session(ctx, c.ID); return g.Hidden }() != model.Shown {
		t.Fatal("the show is still not yours")
	}
}

// What a title was on from the first look is not news; a service that gets
// it later is, and one that drops it and gets it again is news again.
func TestArrivals(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got, _ := s.Arrivals(ctx, LocalUserID, "movie", 9, []string{"netflix"}, t0)
	if got["netflix"].UnixMilli() != 0 {
		t.Fatalf("there from the start: %v", got)
	}
	got, _ = s.Arrivals(ctx, LocalUserID, "movie", 9, []string{"netflix", "hbomax"}, t0.Add(24*time.Hour))
	if !got["hbomax"].Equal(t0.Add(24*time.Hour)) || got["netflix"].UnixMilli() != 0 {
		t.Fatalf("arrived: %v", got)
	}
	s.Arrivals(ctx, LocalUserID, "movie", 9, nil, t0.Add(48*time.Hour))
	got, _ = s.Arrivals(ctx, LocalUserID, "movie", 9, []string{"netflix"}, t0.Add(72*time.Hour))
	if !got["netflix"].Equal(t0.Add(72 * time.Hour)) {
		t.Fatalf("back again: %v", got)
	}
	if err := s.AddWant(ctx, LocalUserID, Want{Kind: "show", TMDB: 5, Title: "X"}, t0); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.Watchlist(ctx, LocalUserID); len(w) != 1 || w[0].Title != "X" {
		t.Fatalf("%+v", w)
	}
	s.RemoveWant(ctx, LocalUserID, "show", 5)
	if w, _ := s.Watchlist(ctx, LocalUserID); len(w) != 0 {
		t.Fatalf("%+v", w)
	}
}

// "I finished it" moves the furthest point to the end of the runtime.
func TestMarkFinished(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	dev, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "")
	sess, _ := s.StartSession(ctx, dev, model.App{ID: "x"}, "", now.Add(-time.Hour))
	if err := s.MarkFinished(ctx, sess.ID); err != ErrNoRuntime {
		t.Errorf("no title: %v", err)
	}
	s.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "The Pez Outlaw", TMDB: 1}, RuntimeMinutes: 85}}, []string{"trakt"}, now)
	if err := s.MarkFinished(ctx, sess.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Session(ctx, sess.ID); got.Position == nil || *got.Position != 85*time.Minute {
		t.Errorf("position %v", got.Position)
	}
	if err := s.MarkFinished(ctx, 999); err != ErrNoRuntime && err != ErrNoSession {
		t.Errorf("missing: %v", err)
	}
}
