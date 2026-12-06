package store

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestRevision(t *testing.T) {
	ctx := context.Background()
	st := openTemp(t)
	dev, _ := st.EnsureDevice(ctx, LocalUserID, "androidtv", "Mi Box", "box")
	rev := func() string {
		r, err := st.Revision(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r0 := rev()
	now := time.Now()
	s, err := st.StartSession(ctx, dev, model.App{ID: "a", Name: "A"}, "", now)
	if err != nil {
		t.Fatal(err)
	}
	r1 := rev()
	if r1 == r0 {
		t.Fatal("a new session left the revision")
	}
	// what each poll writes is not a change worth reloading for
	st.Touch(ctx, s.ID, now.Add(5*time.Second), 5*time.Second, true)
	st.SetPosition(ctx, s.ID, time.Minute)
	if rev() != r1 {
		t.Fatal("a poll's write changed the revision")
	}
	if err := st.SetHidden(ctx, s.ID, model.Ignored, now); err != nil {
		t.Fatal(err)
	}
	if rev() == r1 {
		t.Fatal("hiding left the revision")
	}
}
