package server

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A connection that never says anything is closed at once: closing it used
// to wait for its first byte, and a restart with it.
func TestQuietConnectionCloses(t *testing.T) {
	cert, _, err := dashCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := bothListener{raw, &tls.Config{Certificates: []tls.Certificate{cert}}}
	defer ln.Close()
	for _, reading := range []bool{false, true} {
		c, err := net.Dial("tcp", raw.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		s, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		read := make(chan error, 1)
		if reading { // the server waits for a request on it
			go func() { _, err := s.Read(make([]byte, 1)); read <- err }()
			time.Sleep(50 * time.Millisecond)
		}
		done := make(chan struct{})
		go func() { s.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("reading %v: closing waits for the other side", reading)
		}
		if reading {
			select {
			case err := <-read:
				if err == nil {
					t.Fatal("read something from a quiet connection")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the read goes on after the close")
			}
		}
	}
}

// Another device, even one allowed in, can turn Remote access off but not
// on: the switch in Settings says so, and so does the server.
func TestRemoteTurnedOnOnlyFromHere(t *testing.T) {
	s, _ := setupServer(t)
	rm := newRemote(context.Background(), s.Store, "127.0.0.1:7791")
	mux := http.NewServeMux()
	rm.routes(mux)
	put := func(from, body string) int {
		r := httptest.NewRequest("PUT", "/api/v1/remote", strings.NewReader(body))
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if c := put("relay", `{"on":true}`); c != http.StatusForbidden || rm.on {
		t.Fatalf("turned on from away: %d", c)
	}
	if c := put("127.0.0.1:4000", `{"on":true}`); c != http.StatusOK || !rm.on {
		t.Fatalf("not turned on from here: %d", c)
	}
	if c := put("192.168.1.50:4000", `{"on":false}`); c != http.StatusOK || rm.on {
		t.Fatalf("not turned off from a phone: %d", c)
	}
}
