package server

import (
	"net/http"
	"time"
)

// A connection to a service can die without a word: the computer sleeps, or
// loses IPv6. Go keeps one HTTP/2 connection per service and would go on
// using the dead one, every request timing out, for many minutes. With these
// it asks a quiet connection whether it is there, drops it when nothing
// answers, and the next request opens a new one.
func init() {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		dropDead(t, 10*time.Second, 5*time.Second)
	}
}

// dropDead makes t ping a connection that received nothing for quiet, and
// close it when the answer, or room to write, takes longer than wait.
func dropDead(t *http.Transport, quiet, wait time.Duration) {
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: quiet, PingTimeout: wait, WriteByteTimeout: wait}
}
