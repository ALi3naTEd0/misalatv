package store

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestMoveDeviceKeepsSessionsApart(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	id, err := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Friend's box", "10.0.0.5")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartSession(ctx, id, model.App{ID: "netflix", Name: "Netflix"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveDevice(ctx, "androidtv", "Friend's box", TestUserID); err != nil {
		t.Fatal(err)
	}
	// what it recorded before stays yours, closed
	mine, _ := s.SessionsSince(ctx, LocalUserID, time.Now().Add(-time.Hour))
	test, _ := s.SessionsSince(ctx, TestUserID, time.Now().Add(-time.Hour))
	if len(mine) != 1 || len(test) != 0 || mine[0].EndedAt == nil {
		t.Fatalf("mine %d test %d", len(mine), len(test))
	}
	if _, err := s.StartSession(ctx, id, model.App{ID: "netflix", Name: "Netflix"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.EnsureDevice(ctx, TestUserID, "androidtv", "Friend's box", "10.0.0.5"); again != id {
		t.Fatalf("same device, new id %d", again)
	}
	if err := s.MoveDevice(ctx, "androidtv", "Friend's box", LocalUserID); err != nil {
		t.Fatal(err)
	}
	// leaving test mode: the test play stays out of your history
	mine, _ = s.SessionsSince(ctx, LocalUserID, time.Now().Add(-time.Hour))
	test, _ = s.SessionsSince(ctx, TestUserID, time.Now().Add(-time.Hour))
	if len(mine) != 1 || len(test) != 1 || test[0].EndedAt == nil {
		t.Fatalf("back: mine %d test %d", len(mine), len(test))
	}
}
