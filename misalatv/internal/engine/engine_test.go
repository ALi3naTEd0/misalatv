package engine

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

var t0 = time.Date(2026, 11, 25, 21, 0, 0, 0, time.UTC)

const (
	netflix = "netflix"
	youtube = "youtube.leanback.v4"
	twitch  = "tv.twitch.tv.starshot.lg"
)

type rig struct {
	t      *testing.T
	ctx    context.Context
	st     *store.Store
	dev    Device
	tr     *Tracker
	events []Event
}

func newRig(t *testing.T, titleIDs bool) *rig {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "misalatv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.EnsureDevice(ctx, store.LocalUserID, "webos", "LG TV", "")
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, ctx: ctx, st: st, dev: Device{ID: id, TitleMediaIDs: titleIDs}}
	r.restart(t0)
	return r
}

// restart builds a new tracker on the same database, as after a crash.
func (r *rig) restart(now time.Time) {
	r.t.Helper()
	tr, err := NewTracker(r.ctx, r.st, r.dev, Config{}, now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		r.t.Fatal(err)
	}
	tr.OnEvent = func(e Event) { r.events = append(r.events, e) }
	r.tr = tr
}

type obsOpt func(*model.Observation)

func media(id string) obsOpt { return func(o *model.Observation) { o.MediaID = id } }
func hint(title string) obsOpt {
	return func(o *model.Observation) { o.Hint = model.Hint{Title: title, Season: 1, Episode: 2} }
}
func pos(d time.Duration) obsOpt { return func(o *model.Observation) { o.Position = &d } }
func video(w int, hdr string) obsOpt {
	return func(o *model.Observation) {
		o.Video = &model.Video{Codec: "HEVC", Width: w, Height: w * 9 / 16, HDR: hdr}
	}
}

// at feeds one observation at t0+sec.
func (r *rig) at(sec int, state model.PlayState, app string, opts ...obsOpt) *model.Session {
	r.t.Helper()
	o := model.Observation{DeviceID: r.dev.ID, At: t0.Add(time.Duration(sec) * time.Second), State: state}
	if app != "" {
		o.App = model.App{ID: app, Name: app}
	}
	for _, f := range opts {
		f(&o)
	}
	s, err := r.tr.Observe(r.ctx, o)
	if err != nil {
		r.t.Fatalf("observe at %ds: %v", sec, err)
	}
	return s
}

// play feeds "playing" every 5 s from..to (inclusive), like a 5 s poll.
func (r *rig) play(from, to int, app string, opts ...obsOpt) *model.Session {
	r.t.Helper()
	var s *model.Session
	for sec := from; sec <= to; sec += 5 {
		s = r.at(sec, model.StatePlaying, app, opts...)
	}
	return s
}

func (r *rig) sessions() []*model.Session {
	r.t.Helper()
	rows, err := r.st.DB().QueryContext(r.ctx, "SELECT id FROM sessions ORDER BY id")
	if err != nil {
		r.t.Fatal(err)
	}
	var ids []int64 // read all ids first: the store has a single connection
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	var out []*model.Session
	for _, id := range ids {
		s, err := r.st.Session(r.ctx, id)
		if err != nil {
			r.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (r *rig) wantSessions(n int) []*model.Session {
	r.t.Helper()
	ss := r.sessions()
	if len(ss) != n {
		r.t.Fatalf("%d sessions, want %d", len(ss), n)
	}
	return ss
}

func TestCountsOnlyPlayingTime(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	for sec := 305; sec <= 600; sec += 5 { // paused 5 min: not counted
		r.at(sec, model.StatePaused, netflix, media("m1"))
	}
	r.play(605, 900, netflix, media("m1"))
	s := r.wantSessions(1)[0]
	if want := 595 * time.Second; s.Played != want { // 300 + 295: the first sample after a pause adds nothing
		t.Errorf("played %v, want %v", s.Played, want)
	}
	if !s.Open || !s.StartedAt.Equal(t0) {
		t.Errorf("open=%v started=%v", s.Open, s.StartedAt)
	}
}

func TestGapAfterSuspendNotCounted(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 200, netflix, media("m1"))
	r.play(260, 400, netflix, media("m1")) // 60 s without samples (network drop)
	s := r.wantSessions(1)[0]
	if want := 340 * time.Second; s.Played != want {
		t.Errorf("played %v, want %v", s.Played, want)
	}
}

func TestShortUnidentifiedSessionDropped(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 60, netflix, media("trailer"))
	r.at(65, model.StateIdle, "")
	r.at(130, model.StateIdle, "") // grace over
	r.wantSessions(0)
	if len(r.events) != 2 || r.events[1].Outcome != store.Dropped {
		t.Errorf("events %+v, want opened then dropped", r.events)
	}
}

func TestCloseGrace(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	r.at(305, model.StateOff, "")
	if s := r.at(365, model.StateOff, ""); s == nil {
		t.Fatal("closed at exactly the grace; it must wait longer than close_grace")
	}
	if s := r.at(366, model.StateOff, ""); s != nil {
		t.Fatal("still open after the grace")
	}
	s := r.wantSessions(1)[0]
	if s.Open || s.EndedAt == nil || !s.EndedAt.Equal(t0.Add(300*time.Second)) {
		t.Errorf("ended at %v, want the last time it was seen in the app", s.EndedAt)
	}
}

func TestBriefAppSwitchOutsideRecordedAppsKeepsSession(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	r.at(305, model.StateIdle, "") // home screen for 20 s
	r.at(325, model.StateIdle, "")
	r.play(330, 600, netflix, media("m1"))
	r.wantSessions(1)
}

func TestSwitchingAppsSplits(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	r.play(305, 700, "hbo", media("h1"))
	ss := r.wantSessions(2)
	if ss[0].Open || ss[0].App.ID != netflix || !ss[1].Open || ss[1].App.ID != "hbo" {
		t.Errorf("sessions %+v", ss)
	}
}

func TestPauseTimeout(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	if s := r.at(300+30*60, model.StatePaused, netflix, media("m1")); s == nil {
		t.Fatal("closed at exactly the pause timeout")
	}
	if s := r.at(301+30*60, model.StatePaused, netflix, media("m1")); s != nil {
		t.Fatal("still open after 30 min paused")
	}
	if s := r.wantSessions(1)[0]; s.Open {
		t.Error("session still open")
	}
}

// Prime stays "paused" on its last frame when a film ends: the dashboard
// kept I Like Killing Flies (80 min, paused at 1:18:27) for 30 minutes more.
func TestPausedAtTheEndIsFinished(t *testing.T) {
	const prime = "com.amazon.amazonvideo.livingroom"
	film := func(r *rig, id int64, minutes int, estimated bool) {
		if _, err := r.st.DB().Exec("INSERT INTO items(session_id, kind, title, runtime_min, runtime_estimated) VALUES (?, 'movie', 'Film', ?, ?)", id, minutes, estimated); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name      string
		at        time.Duration
		estimated bool
		unsure    bool
		over      bool
	}{
		{"at the end", 78*time.Minute + 27*time.Second, false, false, true},
		{"past the listed length", 81 * time.Minute, false, false, true},
		{"minutes before it", 75 * time.Minute, false, false, false},
		{"a length that is a guess", 79 * time.Minute, true, false, false},
		{"a place that is not sure", 79 * time.Minute, false, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, true)
			s := r.play(0, 300, prime, pos(c.at))
			film(r, s.ID, 80, c.estimated)
			paused := func(o *model.Observation) { o.Position, o.PositionUnsure = &c.at, c.unsure }
			if r.at(360, model.StatePaused, prime, paused) == nil {
				t.Fatal("closed within the first minute")
			}
			if got := r.at(361, model.StatePaused, prime, paused) == nil; got != c.over {
				t.Fatalf("closed = %v, want %v", got, c.over)
			}
			if !c.over {
				return
			}
			if r.at(400, model.StatePaused, prime, paused) != nil {
				t.Error("open again while still paused")
			}
			// it was a pause after all: the same session goes on
			if got := r.at(420, model.StatePlaying, prime, pos(c.at)); got == nil || got.ID != s.ID {
				t.Errorf("playing on opened %+v, want session %d", got, s.ID)
			}
		})
	}
	t.Run("another title after it", func(t *testing.T) {
		r := newRig(t, true)
		s := r.play(0, 300, prime, pos(79*time.Minute))
		film(r, s.ID, 80, false)
		r.at(361, model.StatePaused, prime, pos(79*time.Minute))
		if got := r.at(400, model.StatePlaying, prime, pos(time.Second)); got == nil || got.ID == s.ID {
			t.Errorf("the next title went into the finished one: %+v", got)
		}
	})
}

// Stopping (the player gone, the app still in front) ends the session in
// minutes; the dashboard kept a stopped Prime episode "playing" for 30.
func TestStopTimeout(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("m1"))
	if s := r.at(300+3*60, model.StateIdle, netflix); s == nil {
		t.Fatal("closed at exactly the stop timeout")
	}
	if s := r.at(301+3*60, model.StateIdle, netflix); s != nil {
		t.Fatal("still open 3 min after stopping")
	}
	if s := r.wantSessions(1)[0]; s.Open {
		t.Error("session still open")
	}
}

// Prime publishes no title (only "PrimeVideo", dropped by the source):
// stopping one title (the player gone) and starting another is two
// sessions, not one.
func TestNoTitleSplitsAfterThePlayerGoes(t *testing.T) {
	r := newRig(t, true)
	const prime = "Prime Video"
	r.play(0, 900, prime)
	r.at(905, model.StateIdle, prime) // stopped: the player is gone
	r.play(925, 1500, prime)
	if ss := r.wantSessions(2); ss[0].Open || !ss[1].Open {
		t.Errorf("sessions %+v", ss)
	}
	// a pause keeps the player: still one viewing
	r.at(1505, model.StatePaused, prime)
	r.play(1510, 1800, prime)
	r.wantSessions(2)
	// an app that names its titles splits on the title, as before
	r.play(1805, 2100, netflix, media("Dark"))
	r.at(2105, model.StateIdle, netflix)
	r.play(2110, 2400, netflix, media("Dark"))
	r.wantSessions(3)
}

// An ad break plays but is not watching: its time is not counted.
func TestAdBreakNotCounted(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 600, netflix, media("Dark"))
	ad := func(o *model.Observation) { o.Ad = true }
	r.play(605, 725, netflix, media("Dark"), ad)
	s := r.play(730, 1030, netflix, media("Dark"))
	if s.Played != 905*time.Second { // 15 min, plus the one poll it took to see the episode back
		t.Errorf("played %v, want 15m5s without the 2-minute break", s.Played)
	}
}

func TestWebOSMediaChangeSplitsOnlyAfterMenu(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("ep1"))
	r.play(305, 600, netflix, media("ep2")) // autoplay / credits: same session
	r.wantSessions(1)
	r.at(605, model.StatePaused, netflix) // back in the app's menu: no media id
	r.play(610, 900, netflix, media("ep5"))
	ss := r.wantSessions(2)
	if ss[0].MediaID != "ep2" || ss[1].MediaID != "ep5" {
		t.Errorf("media ids %q, %q", ss[0].MediaID, ss[1].MediaID)
	}
}

func TestTitleMediaIDsSplitAndReopen(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 600, netflix, media("Dark"), hint("Dark"))
	r.play(605, 1200, netflix, media("Ozark")) // new title: new content right away
	ss := r.wantSessions(2)
	if ss[0].Open || ss[0].Hint.Title != "Dark" || ss[0].Hint.Episode != 2 {
		t.Errorf("first session %+v", ss[0])
	}
	r.play(1205, 1800, "hbo", media("Succession"))
	// Back to Dark two hours later: the Dark session continues.
	s := r.play(2*3600, 2*3600+300, netflix, media("Dark"))
	r.wantSessions(3)
	if s.ID != ss[0].ID || !s.Open {
		t.Errorf("Dark came back as session %d, want %d reopened", s.ID, ss[0].ID)
	}
	if r.events[len(r.events)-1].Kind != Resumed {
		t.Errorf("last event %+v, want resumed", r.events[len(r.events)-1])
	}
}

func TestReopenSkipsIgnoredAndOld(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 600, netflix, media("Dark"))
	r.play(605, 1200, netflix, media("Ozark"))
	first := r.sessions()[0]
	if _, err := r.st.DB().Exec("UPDATE sessions SET hidden = 'ignored' WHERE id = ?", first.ID); err != nil {
		t.Fatal(err)
	}
	r.play(1205, 1500, netflix, media("Dark"))
	r.wantSessions(3)
	ozark := r.sessions()[1]
	if s := r.play(1505, 1800, netflix, media("Ozark")); s.ID != ozark.ID { // not ignored: continues
		t.Errorf("Ozark came back as session %d, want %d", s.ID, ozark.ID)
	}
	r.play(1805, 2000, netflix, media("Mindhunter"))
	r.play(1800+7*3600, 1800+7*3600+300, netflix, media("Ozark")) // 7 h later: new session
	r.wantSessions(5)
}

func TestYouTubeUnderAppMinimumHiddenAsShort(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 600, youtube, media("v1")) // 10 min < 20 min
	r.play(605, 900, netflix, media("m1"))
	s := r.sessions()[0]
	if s.Open || s.Hidden != model.Short {
		t.Errorf("youtube session open=%v hidden=%q, want closed short", s.Open, s.Hidden)
	}
}

func TestIdentifiedShortSessionKept(t *testing.T) {
	r := newRig(t, false)
	s := r.play(0, 60, netflix, media("m1"))
	if _, err := r.st.DB().Exec("INSERT INTO items(session_id, kind, title) VALUES (?, 'movie', 'Short film')", s.ID); err != nil {
		t.Fatal(err)
	}
	r.play(65, 300, "hbo", media("h1"))
	if got := r.sessions()[0]; got.ID != s.ID || got.Hidden != model.Shown {
		t.Errorf("identified short session not kept as shown: %+v", got)
	}
}

func TestExcludedAppNeverRecords(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 900, twitch, media("stream"))
	r.wantSessions(0)
}

func TestNotPlayingDoesNotOpen(t *testing.T) {
	r := newRig(t, false)
	for sec := 0; sec <= 600; sec += 5 {
		r.at(sec, model.StateIdle, netflix) // browsing the catalogue
	}
	r.wantSessions(0)
}

func TestRestartResumesRecentSession(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 600, netflix, media("m1"))
	r.restart(t0.Add(11 * time.Minute)) // seen 1 min ago
	if got := r.wantSessions(1)[0]; got.Played != 600*time.Second {
		t.Fatalf("played %v before resuming", got.Played)
	}
	s := r.at(660, model.StatePlaying, netflix, media("m1"))
	if s.Played != 600*time.Second {
		t.Fatalf("first sample after restart added time: %v", s.Played)
	}
	s = r.play(665, 900, netflix, media("m1"))
	ss := r.wantSessions(1)
	if s.ID != ss[0].ID || ss[0].Played != 600*time.Second+240*time.Second {
		t.Errorf("played %v after resume", ss[0].Played)
	}
}

func TestRestartClosesStaleSession(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 600, netflix, media("m1"))
	r.restart(t0.Add(30 * time.Minute)) // 20 min later: too old
	if s := r.wantSessions(1)[0]; s.Open {
		t.Fatal("stale session kept open after restart")
	}
	r.play(1800, 2100, netflix, media("m1"))
	r.wantSessions(2)
}

func TestDashboardClosedSessionMeanwhile(t *testing.T) {
	r := newRig(t, false)
	s := r.play(0, 600, netflix, media("ep1"))
	// The dashboard's "next episode" closes it; the tracker follows the database.
	if _, err := r.st.CloseSession(r.ctx, s.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	next := r.play(605, 900, netflix, media("ep1"))
	if next.ID == s.ID {
		t.Fatal("kept writing into the session the dashboard closed")
	}
	if got, _ := r.st.Session(r.ctx, s.ID); got.Played != 600*time.Second {
		t.Errorf("closed session changed: played %v", got.Played)
	}
}

func TestPositionVideoAndHDR(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 60, netflix, media("Dune"), video(1280, "SDR"), pos(10*time.Second)) // trailer-ish start
	r.play(65, 900, netflix, media("Dune"), video(3840, "DV"), pos(900*time.Second))
	r.at(905, model.StatePlaying, netflix, media("Dune"), video(1920, "DV"), pos(5*time.Second)) // ABR drop, back to start
	s := r.wantSessions(1)[0]
	if s.Video == nil || s.Video.Width != 3840 || s.Video.HDR != "DV" {
		t.Errorf("video %+v, want the widest (3840) and the longest range (DV)", s.Video)
	}
	if *s.Position != 900*time.Second || *s.LivePosition != 5*time.Second {
		t.Errorf("position %v live %v", *s.Position, *s.LivePosition)
	}
	if s.HDRTime["SDR"] != 60*time.Second || s.HDRTime["DV"] != 840*time.Second+5*time.Second {
		t.Errorf("hdr time %v", s.HDRTime)
	}
}

// The open card follows the stream: HDR now shows even when more time was
// counted as SDR (the kernel log was not read yet). Closing keeps the longest.
func TestOpenCardShowsTheRangeNowPlaying(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 120, netflix, media("Film"), video(3840, "SDR"))
	r.play(125, 180, netflix, media("Film"), video(3840, "HDR10"))
	s := r.wantSessions(1)[0]
	if s.Video == nil || s.Video.HDR != "HDR10" {
		t.Errorf("video %+v, want the range now (HDR10)", s.Video)
	}
	if _, err := r.st.CloseSession(r.ctx, s.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	if s, err := r.st.Session(r.ctx, s.ID); err != nil || s.Video == nil || s.Video.HDR != "" {
		t.Errorf("closed %+v (%v), want the longest (SDR, not shown)", s.Video, err)
	}
}

// An unsure position (its clock not checked after a restart) is shown but
// never raises the furthest point, which is what counts as watched.
func TestUnsurePositionNotCounted(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 300, youtube, media("Film"), pos(300*time.Second))
	unsure := func(o *model.Observation) { o.PositionUnsure = true }
	r.at(305, model.StatePlaying, youtube, media("Film"), pos(76*time.Minute), unsure)
	s := r.wantSessions(1)[0]
	if *s.Position != 300*time.Second || *s.LivePosition != 76*time.Minute {
		t.Errorf("position %v live %v, want 5m0s and 1h16m0s", *s.Position, *s.LivePosition)
	}
}

// A position published now and then (Prime on a phone, else -1) moves on
// while playing without one; the furthest point stays what was seen.
func TestLivePositionMovesOnWithoutSamples(t *testing.T) {
	r := newRig(t, true)
	r.at(0, model.StatePlaying, youtube, media("Film"), pos(3*time.Second))
	r.play(5, 125, youtube, media("Film"))
	s := r.wantSessions(1)[0]
	if *s.LivePosition < 2*time.Minute || *s.LivePosition > 2*time.Minute+10*time.Second || *s.Position != 3*time.Second {
		t.Errorf("live %v position %v, want about 2m8s and 3s", *s.LivePosition, *s.Position)
	}
}

// An episode whose last sample was the held end of its title (Tubi, 3x15)
// goes on from what it has played, not from 100 %.
func TestHeldEndGoesOnFromWhatPlayed(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 900, youtube, media("E15"), pos(2653*time.Second))
	length := 2653 * time.Second
	held := func(o *model.Observation) { o.HeldAt = &length }
	r.play(905, 1000, youtube, media("E15"), held)
	s := r.wantSessions(1)[0]
	if *s.LivePosition < 980*time.Second || *s.LivePosition > 1010*time.Second {
		t.Errorf("live %v, want about 16m40s", *s.LivePosition)
	}
}

func TestHintKeepsFirst(t *testing.T) {
	r := newRig(t, true)
	r.play(0, 300, netflix, media("Dark"), hint("Dark"))
	s := r.play(305, 400, netflix, media("Dark"), hint("Next up: Ozark"))
	if s.Hint.Title != "Dark" {
		t.Errorf("hint %q, want the first one kept", s.Hint.Title)
	}
}

// A page that says its film's year once it has loaded: the session keeps
// the exacter title, so a namesake can be told apart; another title does
// not replace the first.
func TestHintGetsExacter(t *testing.T) {
	r := newRig(t, true)
	plain := func(title string) obsOpt {
		return func(o *model.Observation) { o.Hint = model.Hint{Title: title} }
	}
	r.at(0, model.StatePlaying, "web.pluto", media("/movies/1"), plain("Rocketman"))
	s := r.at(5, model.StatePlaying, "web.pluto", media("/movies/1"), plain("Rocketman (2019)"))
	if s == nil || s.Hint.Title != "Rocketman (2019)" {
		t.Fatalf("hint: %+v", s)
	}
	s = r.at(10, model.StatePlaying, "web.pluto", media("/movies/1"), plain("Rocketman (2019) - Trailer"))
	if s.Hint.Title != "Rocketman (2019)" {
		t.Fatalf("replaced by %q", s.Hint.Title)
	}
}

// A range belongs to the video it was seen in: Hope in HDR10, then an HBO
// episode in SDR on the same box, counts no HDR10 for the episode; and a
// reading with a picture and no range ends HDR within a session.
func TestHDRDoesNotCarryOver(t *testing.T) {
	r := newRig(t, false)
	r.play(0, 300, netflix, media("hope"), video(3840, "HDR10"))
	r.play(305, 600, youtube, media("episode")) // no reading of the picture yet
	r.play(605, 900, youtube, media("episode"), video(1920, ""))
	ss := r.wantSessions(2)
	if ss[0].HDRTime["HDR10"] == 0 {
		t.Errorf("Hope: %v", ss[0].HDRTime)
	}
	if ss[1].HDRTime["HDR10"] != 0 || ss[1].Video == nil || ss[1].Video.HDR != "" {
		t.Errorf("the SDR episode counted %v", ss[1].HDRTime)
	}

	r2 := newRig(t, false)
	r2.play(0, 300, netflix, media("m"), video(3840, "HDR10"))
	r2.play(305, 600, netflix, media("m"), video(1920, "")) // the stream dropped to SDR
	s2 := r2.wantSessions(1)[0]
	if got := s2.HDRTime["HDR10"]; got < 290*time.Second || got > 305*time.Second {
		t.Errorf("HDR10 for %v, want the first 5 minutes", got)
	}
	// then mostly SDR: the session is SDR
	r2.play(605, 1500, netflix, media("m"), video(1920, ""))
	if s2 = r2.wantSessions(1)[0]; s2.Video == nil || s2.Video.HDR != "" {
		t.Errorf("mostly SDR, shown as %+v (%v)", s2.Video, s2.HDRTime)
	}
}
