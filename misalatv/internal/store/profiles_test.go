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

func TestRenameBrowser(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	id, _ := s.EnsureDevice(ctx, LocalUserID, "browser", "Firefox 2", "browser-x")
	tv, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Android TV", "10.0.0.5")
	if _, err := s.StartSession(ctx, id, model.App{ID: "web.tubi", Name: "Tubi"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameBrowser(ctx, id, "Work"); err != nil {
		t.Fatal(err)
	}
	devs, _ := s.Devices(ctx, LocalUserID)
	if devs[id].Name != "Work" || devs[id].Linked != "Firefox 2" {
		t.Errorf("renamed: %+v", devs[id])
	}
	if by, _ := s.ServiceDevices(ctx, LocalUserID); len(by["web.tubi"]) != 1 || by["web.tubi"][0] != "Work" {
		t.Errorf("services: %v", by)
	}
	// the name it was linked as still finds it: same device, same history
	if again, _ := s.EnsureDevice(ctx, LocalUserID, "browser", "Firefox 2", "browser-x"); again != id {
		t.Errorf("a new device %d", again)
	}
	for _, back := range []string{"", "Firefox 2"} {
		if err := s.RenameBrowser(ctx, id, back); err != nil {
			t.Fatal(err)
		}
		if devs, _ = s.Devices(ctx, LocalUserID); devs[id].Name != "Firefox 2" || devs[id].Linked != "" {
			t.Errorf("%q: %+v", back, devs[id])
		}
	}
	if err := s.RenameBrowser(ctx, tv, "Work"); err != ErrNoBrowser {
		t.Errorf("a TV was renamed: %v", err)
	}
}

// The open session of a moved device is closed for good: resumed, a test
// play would end in your history.
func TestMoveDeviceClosesTheOpenSession(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	id, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Box", "10.0.0.5")
	if _, err := s.StartSession(ctx, id, model.App{ID: "netflix", Name: "Netflix"}, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveDevice(ctx, "androidtv", "Box", TestUserID); err != nil {
		t.Fatal(err)
	}
	if open, err := s.OpenSession(ctx, id); err != nil || open != nil {
		t.Fatalf("still open: %+v %v", open, err)
	}
	dead, cancel := context.WithCancel(ctx)
	cancel()
	if s.MoveDevice(dead, "androidtv", "Box", LocalUserID) == nil {
		t.Fatal("a failure was not told")
	}
}
