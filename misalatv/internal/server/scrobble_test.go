package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

type fakeLive struct {
	sink.Sink
	calls []string
}

func (f *fakeLive) Name() string { return "trakt" }
func (f *fakeLive) Scrobble(_ context.Context, action string, it model.Item, p float64) (bool, error) {
	f.calls = append(f.calls, fmt.Sprintf("%s %s %.0f", action, it.Title, p))
	return action == "stop" && p >= 80, nil
}

func ep(id int64, title string) model.Item {
	return model.Item{ID: id, Identity: model.Identity{Kind: model.KindEpisode, Title: title, TMDB: 1, Season: 1, Episode: int(id)}, RuntimeMinutes: 50}
}

func TestScrobblerFollowsPlayback(t *testing.T) {
	ctx := context.Background()
	f := &fakeLive{}
	sc := &scrobbler{sinks: []sink.Live{f}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t0 := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	at := func(min float64) time.Time { return t0.Add(time.Duration(min * float64(time.Minute))) }
	a := ep(1, "A")
	tv := func(state model.PlayState, progress float64) []play {
		return []play{{device: "tv:box", session: 7, item: a, state: state, progress: progress}}
	}

	sc.update(ctx, tv(model.StatePlaying, 0), at(0))
	sc.update(ctx, tv(model.StatePlaying, 10), at(5)) // 5 min of 50 = 10 %: nothing to tell
	if !sc.Following(7, "trakt") || sc.Following(7, "simkl") {
		t.Fatal("following for trakt only")
	}
	sc.update(ctx, tv(model.StatePaused, 20), at(10))
	sc.update(ctx, tv(model.StatePlaying, 20), at(12))
	sc.update(ctx, tv(model.StatePlaying, 60), at(13)) // a seek forward
	sc.update(ctx, tv(model.StatePaused, 85), at(25))  // past 80 %: no pause
	sc.update(ctx, nil, at(26))                        // the box stopped
	if sc.Following(7, "trakt") {
		t.Fatal("stopped: the usual send may check it")
	}
	want := "start A 0|pause A 20|start A 20|start A 60|stop A 85"
	if got := strings.Join(f.calls, "|"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestScrobblerStopBelowYourThresholdStaysInProgress(t *testing.T) {
	ctx := context.Background()
	f := &fakeLive{}
	sc := &scrobbler{sinks: []sink.Live{f}, threshold: 90, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	now := time.Now()
	a, b := ep(1, "A"), ep(2, "B")
	sc.update(ctx, []play{{device: "tv:box", session: 7, item: a, state: model.StatePlaying, progress: 70}}, now)
	// autoplay: the next episode on the same device, A ended at 85 %
	sc.update(ctx, []play{{device: "tv:box", session: 7, item: a, state: model.StatePlaying, progress: 85}}, now.Add(7*time.Minute+30*time.Second))
	sc.update(ctx, []play{{device: "tv:box", session: 8, item: b, state: model.StatePlaying, progress: 0}}, now.Add(8*time.Minute))
	want := "start A 70|stop A 79|start B 0" // 85 % < your 90 %: kept in progress, not watched
	if got := strings.Join(f.calls, "|"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if sc.Following(7, "trakt") || !sc.Following(8, "trakt") {
		t.Fatal("A is done, B is followed")
	}
}

func TestProgressNeedsARealRuntimeAndPosition(t *testing.T) {
	pos := 25 * time.Minute
	if p, ok := progressOf(ep(1, "A"), &pos); !ok || p != 50 {
		t.Fatalf("%v %v", p, ok)
	}
	est := ep(1, "A")
	est.RuntimeEstimated = true
	if _, ok := progressOf(est, &pos); ok {
		t.Fatal("an estimated runtime is not followed live")
	}
	if _, ok := progressOf(ep(1, "A"), nil); ok {
		t.Fatal("no position, no progress")
	}
}

// flakyLive is a destination whose first start fails, like Simkl's TLS
// handshake timing out.
type flakyLive struct {
	fakeLive
	name  string
	fails int
	err   error // nil: a network hiccup
}

func (f *flakyLive) Name() string { return f.name }
func (f *flakyLive) Scrobble(ctx context.Context, action string, it model.Item, p float64) (bool, error) {
	if action == "start" && f.fails > 0 {
		f.fails--
		f.calls = append(f.calls, "fail "+action)
		if f.err != nil {
			return false, f.err
		}
		return false, fmt.Errorf("TLS handshake timeout")
	}
	return f.fakeLive.Scrobble(ctx, action, it, p)
}

func TestScrobblerRetriesAFailedStart(t *testing.T) {
	ctx := context.Background()
	trakt := &fakeLive{}
	simkl := &flakyLive{name: "simkl", fails: 1}
	sc := &scrobbler{sinks: []sink.Live{trakt, simkl}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t0 := time.Date(2026, 12, 2, 21, 0, 0, 0, time.UTC)
	a := ep(1, "A")
	tv := func(progress float64) []play {
		return []play{{device: "tv:box", session: 121, item: a, state: model.StatePlaying, progress: progress}}
	}
	sc.update(ctx, tv(19), t0)
	sc.update(ctx, tv(19.2), t0.Add(5*time.Second)) // retried for Simkl only
	sc.update(ctx, tv(19.4), t0.Add(10*time.Second))
	if got := strings.Join(trakt.calls, "|"); got != "start A 19" {
		t.Errorf("trakt: %s", got)
	}
	if got := strings.Join(simkl.calls, "|"); got != "fail start|start A 19" {
		t.Errorf("simkl: %s", got)
	}
}

// A show the service does not have (404) is not asked again every few
// seconds while it plays.
func TestScrobblerDoesNotRetryNotFound(t *testing.T) {
	ctx := context.Background()
	trakt := &flakyLive{name: "trakt", fails: 5, err: &sink.Status{Code: 404, Body: `{"error":"item_not_found"}`}}
	sc := &scrobbler{sinks: []sink.Live{trakt}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t0 := time.Date(2026, 12, 2, 21, 0, 0, 0, time.UTC)
	tv := func(progress float64) []play {
		return []play{{device: "tv:box", session: 121, item: ep(1, "A"), state: model.StatePlaying, progress: progress}}
	}
	sc.update(ctx, tv(19), t0)
	sc.update(ctx, tv(19.2), t0.Add(5*time.Second))
	sc.update(ctx, tv(19.4), t0.Add(10*time.Second))
	if got := strings.Join(trakt.calls, "|"); got != "fail start" {
		t.Errorf("trakt: %s", got)
	}
}

// Asked to wait (Trakt, 2026-12-13: "Bikram" was identified while Trakt had
// asked to wait until 22:25), the start goes out once the wait is over, with
// where the film is by then, and nothing is asked before.
func TestScrobblerStartsOnceTheWaitIsOver(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 13, 22, 16, 0, 0, time.UTC)
	trakt := &flakyLive{name: "trakt", fails: 1, err: &sink.RateLimited{Until: t0.Add(9 * time.Minute)}}
	sc := &scrobbler{sinks: []sink.Live{trakt}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for s := 0; s <= 600; s += 5 { // 10 minutes of 50
		at := time.Duration(s) * time.Second
		sc.update(ctx, []play{{device: "tv:box", session: 394, item: ep(1, "A"), state: model.StatePlaying,
			progress: 100 * at.Minutes() / 50}}, t0.Add(at))
	}
	if got := strings.Join(trakt.calls, "|"); got != "fail start|start A 18" {
		t.Errorf("trakt: %s", got)
	}
}

// "Not mine" while it plays: Live goes quiet, no stop that could mark it
// watched.
func TestScrobblerForgetsAHiddenSessionWithoutAStop(t *testing.T) {
	ctx := context.Background()
	f := &fakeLive{}
	sc := &scrobbler{sinks: []sink.Live{f}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t0 := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	a := ep(1, "A")
	sc.update(ctx, []play{{device: "tv:box", session: 7, item: a, state: model.StatePlaying, progress: 85}}, t0)
	sc.forget([]int64{7})
	sc.update(ctx, nil, t0.Add(5*time.Second))
	if sc.Following(7, "trakt") {
		t.Fatal("still following")
	}
	if got := strings.Join(f.calls, "|"); got != "start A 85" {
		t.Fatalf("got %s", got)
	}
}

func TestScrobblerTellsWatched(t *testing.T) {
	ctx := context.Background()
	f := &fakeLive{}
	var got []string
	sc := &scrobbler{sinks: []sink.Live{f}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		watched: func(_ context.Context, id int64, sk string) { got = append(got, fmt.Sprintf("%d %s", id, sk)) }}
	t0 := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	a := ep(3, "A")
	sc.update(ctx, []play{{device: "plex:box", session: 7, item: a, state: model.StatePlaying, progress: 0}}, t0)
	sc.update(ctx, []play{{device: "plex:box", session: 7, item: a, state: model.StatePlaying, progress: 95}}, t0.Add(time.Minute))
	sc.update(ctx, nil, t0.Add(2*time.Minute))
	// Plex alone (nothing recorded): nothing to settle
	b := ep(4, "B")
	b.ID = 0
	sc.update(ctx, []play{{device: "plex:tv", item: b, state: model.StatePlaying, progress: 0}}, t0.Add(3*time.Minute))
	sc.update(ctx, []play{{device: "plex:tv", item: b, state: model.StatePlaying, progress: 95}}, t0.Add(4*time.Minute))
	sc.update(ctx, nil, t0.Add(5*time.Minute))
	if strings.Join(got, "|") != "3 trakt" {
		t.Fatalf("got %v", got)
	}
}

type answerLive struct {
	fakeLive
	err error
}

func (f *answerLive) Scrobble(context.Context, string, model.Item, float64) (bool, error) {
	return false, f.err
}

// The answer to a start says whether the destination has the title; a rate
// limit or a hiccup says nothing.
func TestScrobblerTellsFound(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, "trakt true"},
		{&sink.Status{Code: 404}, "trakt false"},
		{&sink.Status{Code: 503}, ""},
		{&sink.RateLimited{}, ""},
	} {
		got := ""
		sc := &scrobbler{sinks: []sink.Live{&answerLive{err: c.err}}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			found: func(_ context.Context, sk string, _ model.Item, has bool, _ string) { got = fmt.Sprint(sk, " ", has) }}
		sc.update(context.Background(), []play{{device: "tv:box", session: 7, item: ep(1, "A"), state: model.StatePlaying}}, time.Now())
		if got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}

type findLive struct{ answerLive }

func (f *findLive) Find(context.Context, model.Item) (string, error) {
	return "https://simkl.com/movies/1/a", nil
}

// Asked to wait, its page is still found where the service allows it.
func TestScrobblerFindsThePageWhileItWaits(t *testing.T) {
	got := ""
	sc := &scrobbler{sinks: []sink.Live{&findLive{answerLive{err: &sink.RateLimited{}}}}, threshold: 80, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		found: func(_ context.Context, _ string, _ model.Item, has bool, page string) {
			got = fmt.Sprint(has, " ", page)
		}}
	sc.update(context.Background(), []play{{device: "tv:box", session: 7, item: ep(1, "A"), state: model.StatePlaying}}, time.Now())
	if got != "true https://simkl.com/movies/1/a" {
		t.Errorf("%q", got)
	}
}

func TestVideoRuntime(t *testing.T) {
	dur := func(d time.Duration) *time.Duration { return &d }
	film := model.Item{Identity: model.Identity{Kind: model.KindMovie, TMDB: 1851456}}
	known, guessed, episode := film, film, film
	known.RuntimeMinutes = 84
	guessed.Guessed = true
	episode.Kind = model.KindEpisode
	whole := model.Observation{Position: dur(time.Minute), Duration: dur(5414 * time.Second)}
	clip, ad, live := whole, whole, whole
	clip.Duration = dur(3 * time.Minute)
	ad.Ad = true
	live.Duration = nil
	for _, c := range []struct {
		name string
		it   model.Item
		o    model.Observation
		want int
	}{
		{"unknown length", film, whole, 90},
		{"known", known, whole, 0},
		{"guessed", guessed, whole, 0},
		{"episode", episode, whole, 0},
		{"trailer", film, clip, 0},
		{"ad", film, ad, 0},
		{"live", film, live, 0},
	} {
		if got := videoRuntime(c.it, c.o); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestAppEpisodeRuntime(t *testing.T) {
	dur := func(d time.Duration) *time.Duration { return &d }
	slot := model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 316961, Season: 1, Episode: 3}, RuntimeMinutes: 55, RuntimeEstimated: true}
	unknown, known, guessed, film := slot, slot, slot, slot
	unknown.RuntimeMinutes, unknown.RuntimeEstimated = 0, false
	known.RuntimeEstimated = false
	guessed.Guessed = true
	film.Kind = model.KindMovie
	whole := model.Observation{Position: dur(time.Minute), Duration: dur(44*time.Minute + 20*time.Second)}
	preview, ad, endless, nopos := whole, whole, whole, whole
	preview.Duration = dur(2 * time.Minute)
	ad.Ad = true
	endless.Duration = dur(24 * time.Hour)
	nopos.Position = nil
	for _, c := range []struct {
		name string
		it   model.Item
		o    model.Observation
		want int
	}{
		{"estimated", slot, whole, 44},
		{"unknown", unknown, whole, 44},
		{"known", known, whole, 0},
		{"guessed", guessed, whole, 0},
		{"film", film, whole, 0},
		{"preview", slot, preview, 0},
		{"ad", slot, ad, 0},
		{"endless", slot, endless, 0},
		{"no position", slot, nopos, 0},
	} {
		if got := appEpisodeRuntime(c.it, c.o); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
