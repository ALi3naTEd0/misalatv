//go:build linux && !android

package server

import (
	"bufio"
	"net"
	"os"
	"strings"
	"testing"
)

// A /proc/net/tcp line is read the way the kernel writes it.
func TestFindPeerReadsProcNet(t *testing.T) {
	listing := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1E6F 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1 1 0000000000000000 100 0 0 10 0
   1: 0100007F:D431 0100007F:1E6F 01 00000000:00000000 00:00000000 00000000  1001        0 2 1 0000000000000000 20 4 30 10 -1`
	self := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0xD431}
	peer := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7791}
	if uid, ok := findPeer(bufio.NewScanner(strings.NewReader(listing)), self, peer); !ok || uid != 1001 {
		t.Fatalf("uid %d ok %v, want 1001", uid, ok)
	}
	v6 := `   0: 00000000000000000000000001000000:D431 00000000000000000000000001000000:1E6F 01 0:0 0:0 0 1002 0 3`
	if uid, ok := findPeer(bufio.NewScanner(strings.NewReader(v6)), &net.TCPAddr{IP: net.IPv6loopback, Port: 0xD431}, &net.TCPAddr{IP: net.IPv6loopback, Port: 7791}); !ok || uid != 1002 {
		t.Fatalf("v6: uid %d ok %v", uid, ok)
	}
}

// A connection this user makes to the dashboard is this user's.
func TestPeerUIDOfOwnConnection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			defer c.Close()
			buf := make([]byte, 1)
			c.Read(buf)
		}
	}()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// as the server sees it: its own address, and the client's
	uid, ok := peerUID(c.RemoteAddr(), c.LocalAddr())
	if !ok || uid != os.Getuid() {
		t.Fatalf("uid %d ok %v, want %d", uid, ok, os.Getuid())
	}
	if otherUser(c.RemoteAddr(), c.LocalAddr()) {
		t.Fatal("this user's own connection taken for another user's")
	}
}
