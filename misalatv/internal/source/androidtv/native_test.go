package androidtv

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestSnapshotWithoutFront(t *testing.T) {
	// The app on the box may not know the app in front: the one playing is it.
	snap := Snapshot{Awake: true, UptimeMS: 70_000, Sessions: []Session{
		{Package: "com.google.android.youtube.tv", State: 2, Position: 1000, Speed: 1, Updated: 10_000, Actions: -1, Title: "Old video"},
		{Package: "com.tubitv", State: 3, Position: 5000, Speed: 1, Updated: 60_000, Actions: 895, Title: "Madre", Subtitle: "Tubi"},
	}}
	var o model.Observation
	applySnapshot(snap, &o)
	if o.State != model.StatePlaying || o.App.ID != "com.tubitv" || o.App.Name != "Tubi" || o.Hint.Title != "Madre" {
		t.Fatalf("got %+v", o)
	}
	if o.Position == nil || *o.Position != 15*time.Second {
		t.Fatalf("position %v, want 15s (5 s at 60 s, read at 70 s)", o.Position)
	}
	snap.Awake = false
	o = model.Observation{}
	applySnapshot(snap, &o)
	if o.State != model.StateOff {
		t.Fatalf("screen off: got %v", o.State)
	}
	// A paused session in the background is what is left; the launcher in front says idle.
	snap = Snapshot{Awake: true, Front: "com.google.android.apps.tv.launcherx", Sessions: snap.Sessions}
	o = model.Observation{}
	applySnapshot(snap, &o)
	if o.State != model.StateIdle {
		t.Fatalf("launcher in front: got %v", o.State)
	}
}

func TestSnapshotMatchesADB(t *testing.T) {
	// The same box read over ADB and reported by the app gives the same observation.
	out := "  mWakefulness=Awake\n@@\n  topResumedActivity=ActivityRecord{1 u0 com.netflix.ninja/.MainActivity t9}\n@@\n100.00 50.00\n@@\n" +
		"Sessions Stack - have 1 sessions:\n" +
		"    Netflix com.netflix.ninja/Netflix (userId=0)\n" +
		"      package=com.netflix.ninja\n" +
		"      state=PlaybackState {state=PLAYING(3), position=60000, buffered position=0, speed=1.0, updated=95000, actions=3669, custom actions=[], active item id=-1, error=null}\n" +
		"      description=Pride and Prejudice, Episode 1, null\n"
	var adb, app model.Observation
	parseState(out, &adb)
	applySnapshot(Snapshot{Awake: true, Front: "com.netflix.ninja", UptimeMS: 100_000, Sessions: []Session{
		{Package: "com.netflix.ninja", State: 3, Position: 60_000, Speed: 1, Updated: 95_000, Actions: 3669, Title: "Pride and Prejudice", Subtitle: "Episode 1"},
	}}, &app)
	if adb.State != model.StatePlaying || adb.Hint.Title != app.Hint.Title || adb.Hint.Subtitle != app.Hint.Subtitle || adb.App != app.App || adb.Position == nil || app.Position == nil || *adb.Position != *app.Position {
		t.Fatalf("adb %+v\napp %+v", adb, app)
	}
}

func TestLocalReportsAndGoesOff(t *testing.T) {
	l := NewLocal(7)
	got := make(chan model.Observation, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go l.Run(ctx, func(o model.Observation) { got <- o })
	l.Report(Snapshot{Awake: true, Front: "com.tubitv", Sessions: []Session{{Package: "com.tubitv", State: 3, Position: -1, Actions: -1, Title: "Madre"}}})
	o := <-got
	if o.DeviceID != 7 || o.State != model.StatePlaying || o.Hint.Title != "Madre" {
		t.Fatalf("got %+v", o)
	}
	// Report never blocks: the latest state wins.
	for range 5 {
		l.Report(Snapshot{})
	}
}

// Prime's phone app: playing, but its odd positions are not the film's.
func TestPrimePhonePositionIgnored(t *testing.T) {
	s := Snapshot{Awake: true, UptimeMS: 10_000, Sessions: []Session{
		{Package: "com.amazon.avod.thirdpartyclient", State: 3, Position: 16, Speed: 1, Updated: 9_000, Actions: 642},
	}}
	var o model.Observation
	applySnapshot(s, &o)
	if o.State != model.StatePlaying || o.App.Name != "Prime Video" || o.Position != nil {
		t.Errorf("state %v app %v position %v, want playing Prime Video with no position", o.State, o.App, o.Position)
	}
}

// Prime's phone app names no title: a new player session is new content.
func TestPrimePhonePlayerIsTheMediaID(t *testing.T) {
	snap := func(player string) Snapshot {
		return Snapshot{Awake: true, UptimeMS: 10_000, Sessions: []Session{
			{Package: "com.amazon.avod.thirdpartyclient", State: 3, Position: -1, Speed: 1, Tag: "androidx.media3.session.id.XPMediaSession_1"},
			{Package: "com.amazon.avod.thirdpartyclient", State: 0, Position: -1, Tag: "androidx.media3.session.id.UIPlayerV2MediaSession_" + player},
		}}
	}
	var a, b model.Observation
	applySnapshot(snap("066272d3"), &a)
	applySnapshot(snap("9f1c2e44"), &b)
	if a.MediaID == "" || a.MediaID == b.MediaID || a.State != model.StatePlaying {
		t.Errorf("media ids %q %q (state %v), want two different ones", a.MediaID, b.MediaID, a.State)
	}
}

// A package name the box would never report ("a." from a bad report) is
// dropped, not a crash.
func TestSnapshotOddPackage(t *testing.T) {
	for _, pkg := range []string{"a.", ".", "a b", "x"} {
		snap := Snapshot{Awake: true, UptimeMS: 70_000, Sessions: []Session{{Package: pkg, State: 3, Position: 1000, Speed: 1, Updated: 60_000, Actions: 895, Title: "T"}}}
		var o model.Observation
		applySnapshot(snap, &o) // must not panic
		if o.App.ID != "" && o.App.Name == "" {
			t.Errorf("%q: an app with no name", pkg)
		}
	}
}
