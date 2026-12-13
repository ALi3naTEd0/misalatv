package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A connection that went dead is dropped: the next requests use a new one.
func TestDropDead(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Proto) }))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	var dead atomic.Bool // the first connection carries nothing any more
	var dials atomic.Int32
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		c, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err == nil && dials.Add(1) == 1 {
			c = &deadConn{Conn: c, dead: &dead}
		}
		return c, err
	}
	dropDead(tr, 50*time.Millisecond, 50*time.Millisecond)
	defer tr.CloseIdleConnections()
	get := func(wait time.Duration) error {
		ctx, cancel := context.WithTimeout(t.Context(), wait)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
		resp, err := tr.RoundTrip(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if b, _ := io.ReadAll(resp.Body); string(b) != "HTTP/2.0" {
			t.Fatalf("proto %q", b)
		}
		return nil
	}
	if err := get(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	dead.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for get(300*time.Millisecond) != nil {
		if time.Now().After(deadline) {
			t.Fatal("still on the dead connection")
		}
	}
	if n := dials.Load(); n < 2 {
		t.Errorf("%d connections, want a new one", n)
	}
}

// deadConn swallows what is written once dead, so no answer ever comes.
type deadConn struct {
	net.Conn
	dead *atomic.Bool
}

func (c *deadConn) Write(b []byte) (int, error) {
	if c.dead.Load() {
		return len(b), nil
	}
	return c.Conn.Write(b)
}
