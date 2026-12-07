package browser

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestObservation(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	o, ok := Event{State: "playing", Site: "youtube", MediaID: "abc", Title: "A video", Artist: "A channel",
		Position: 61.5, Duration: 600, Width: 1920, Height: 1080}.Observation(7, at)
	if !ok || o.State != model.StatePlaying || o.App.ID != "web.youtube" || o.App.Name != "YouTube" ||
		o.Hint.Title != "A video" || o.Hint.Subtitle != "A channel" || o.MediaID != "abc" || o.DeviceID != 7 {
		t.Fatalf("got %+v", o)
	}
	if *o.Position != 61500*time.Millisecond || *o.Duration != 10*time.Minute || o.Video.Height != 1080 {
		t.Fatalf("position %v duration %v video %+v", *o.Position, *o.Duration, o.Video)
	}
	// paused, no id: the title is the media id; a site naming only itself has no title
	o, _ = Event{State: "paused", Site: "netflix", Title: "Netflix", Position: 10}.Observation(7, at)
	if o.State != model.StatePaused || o.Hint.Title != "" || o.MediaID != "" || o.Position != nil || o.Duration != nil {
		t.Fatalf("got %+v", o)
	}
	o, _ = Event{State: "paused", Site: "hbomax", Title: "Part 1", Album: "Telemarketers", Duration: 3000, Position: 0}.Observation(7, at)
	if o.MediaID != "Part 1" || o.Hint.Subtitle != "Telemarketers" || o.Position == nil || *o.Position != 0 {
		t.Fatalf("got %+v", o)
	}
	o, _ = Event{State: "playing", Site: "netflix", MediaID: "82023392", Title: "Episode 1", Artist: "Pride and Prejudice", Season: 1, Episode: 1}.Observation(7, at)
	if o.Hint.Season != 1 || o.Hint.Episode != 1 || o.Hint.Subtitle != "Pride and Prejudice" {
		t.Fatalf("netflix: %+v", o.Hint)
	}
	if o, ok := (Event{State: "idle"}).Observation(7, at); !ok || o.State != model.StateIdle || o.App.ID != "" {
		t.Fatalf("idle: %+v", o)
	}
	if _, ok := (Event{State: "playing", Site: "evil"}).Observation(7, at); ok {
		t.Fatal("an unknown site was taken")
	}
}

func TestSourceGoesOffWhenQuiet(t *testing.T) {
	h := &Hub{}
	s := &Source{Hub: h, DeviceID: 3, Silence: 60 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan model.Observation, 8)
	go s.Run(ctx, func(o model.Observation) { got <- o })
	deadline := time.Now().Add(2 * time.Second)
	for !h.Send(model.Observation{DeviceID: 3, State: model.StatePlaying}) {
		if time.Now().After(deadline) {
			t.Fatal("source never joined")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if o := <-got; o.State != model.StatePlaying {
		t.Fatalf("first: %+v", o)
	}
	select {
	case o := <-got:
		if o.State != model.StateOff {
			t.Fatalf("then: %+v", o)
		}
	case <-time.After(time.Second):
		t.Fatal("never went off")
	}
	// and says so again: the engine closes the session only once off has
	// lasted its grace (a session stayed open when it said it once)
	select {
	case o := <-got:
		if o.State != model.StateOff {
			t.Fatalf("again: %+v", o)
		}
	case <-time.After(time.Second):
		t.Fatal("said off only once")
	}
	if h.Send(model.Observation{DeviceID: 9}) {
		t.Fatal("a device without a source took a report")
	}
}

func TestSourceOffWithoutReports(t *testing.T) {
	s := &Source{Hub: &Hub{}, DeviceID: 3, Silence: 60 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan model.Observation, 8)
	go s.Run(ctx, func(o model.Observation) { got <- o })
	select {
	case o := <-got:
		if o.State != model.StateOff {
			t.Fatalf("got %+v", o)
		}
	case <-time.After(time.Second):
		t.Fatal("a browser that never reports never went off")
	}
}
