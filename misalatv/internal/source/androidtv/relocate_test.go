package androidtv

import (
	"context"
	"crypto/rsa"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func boxes(t *testing.T) (*Key, *fakeADBD, *fakeADBD, *fakeADBD) {
	t.Helper()
	key, err := LoadOrCreateKey(filepath.Join(t.TempDir(), "adbkey"))
	if err != nil {
		t.Fatal(err)
	}
	pub := []*rsa.PublicKey{&key.priv.PublicKey}
	stranger := &fakeADBD{} // a box that never trusted this computer
	other := &fakeADBD{trusted: pub, shell: map[string]string{"getprop ro.serialno": "OTHER\n"}}
	ours := &fakeADBD{trusted: pub, shell: map[string]string{"getprop ro.serialno": "ABC123\n"}}
	for _, f := range []*fakeADBD{stranger, other, ours} {
		f.start(t)
	}
	return key, stranger, other, ours
}

// gone is an address nothing answers: a port just freed (127.0.0.2 is not
// on macOS's loopback, where dialing it hangs instead of failing).
func gone(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func TestLookFindsTheBoxByItsSerial(t *testing.T) {
	key, stranger, other, ours := boxes(t)
	s := &Source{Addr: gone(t), Serial: "ABC123",
		Find: func(context.Context) []string { return []string{stranger.addr, other.addr, ours.addr} }}
	c, addr := s.look(context.Background(), key)
	if c == nil || addr != ours.addr {
		t.Fatalf("found %q, want %q", addr, ours.addr)
	}
	c.Close()
	if stranger.gotPubKy != "" {
		t.Fatal("looking must never ask a box that does not trust us to allow debugging")
	}

	// Gone from the network: nothing found, nothing else taken.
	s.Find = func(context.Context) []string { return []string{stranger.addr, other.addr} }
	if c, addr := s.look(context.Background(), key); c != nil {
		t.Fatalf("took %q, which is another box", addr)
	}
}

func TestRunFollowsTheBoxToItsNewAddress(t *testing.T) {
	_, _, _, ours := boxes(t)
	keyPath := filepath.Join(t.TempDir(), "k")
	// the source loads the key from its path: give it the trusted one
	k2, err := LoadOrCreateKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	ours.trusted = append(ours.trusted, &k2.priv.PublicKey)

	moved := make(chan [2]string, 4)
	s := &Source{Addr: gone(t), KeyPath: keyPath, Poll: 10 * time.Millisecond, Retry: 10 * time.Millisecond,
		Find:  func(context.Context) []string { return []string{ours.addr} },
		Moved: func(addr, serial string) { moved <- [2]string{addr, serial} }}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go s.Run(ctx, func(model.Observation) {})
	select {
	case m := <-moved:
		if m != [2]string{ours.addr, "ABC123"} {
			t.Fatalf("moved to %v", m)
		}
	case <-ctx.Done():
		t.Fatal("the box was never found at its new address")
	}
}

// With the box's app reporting, the box is looked for only where the app
// reports from: the network is not searched (each host dialed would get a
// signature it could pass on to the box).
func TestLookOnlyWhereTheAppReports(t *testing.T) {
	key, _, _, ours := boxes(t)
	l := NewLocal(1)
	l.NoteFrom("127.0.0.1")
	s := &Source{Addr: gone(t), Serial: "ABC123", App: l,
		Find: func(context.Context) []string { return []string{ours.addr} }}
	if c, addr := s.look(context.Background(), key); c != nil {
		c.Close()
		t.Fatalf("searched the network and took %q", addr)
	}
	l.NoteFrom("relay") // not an address: kept as it was
	if l.From() != "127.0.0.1" {
		t.Fatalf("from %q", l.From())
	}
}
