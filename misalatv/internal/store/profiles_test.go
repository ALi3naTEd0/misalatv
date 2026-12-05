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
	id, err := s.EnsureDevice(ctx, LocalUserID, "roku", "Roku", "10.0.0.5")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartSession(ctx, id, model.App{ID: "netflix", Name: "Netflix"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveDevice(ctx, "roku", "Roku", TestUserID); err != nil {
		t.Fatal(err)
	}
	mine, _ := s.SessionsSince(ctx, LocalUserID, time.Now().Add(-time.Hour))
	test, _ := s.SessionsSince(ctx, TestUserID, time.Now().Add(-time.Hour))
	if len(mine) != 0 || len(test) != 1 {
		t.Fatalf("mine %d test %d", len(mine), len(test))
	}
	if again, _ := s.EnsureDevice(ctx, TestUserID, "roku", "Roku", "10.0.0.5"); again != id {
		t.Fatalf("same device, new id %d", again)
	}
	if err := s.MoveDevice(ctx, "roku", "Roku", LocalUserID); err != nil {
		t.Fatal(err)
	}
	if mine, _ = s.SessionsSince(ctx, LocalUserID, time.Now().Add(-time.Hour)); len(mine) != 1 {
		t.Fatalf("back: %d", len(mine))
	}
}
