package sink

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A Retry-After of hours (a daily limit) is not waited out in place: the
// call fails at once and nothing is asked until then.
func TestLongRetryAfter(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "24321")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := &Client{Sleep: func(context.Context, time.Duration) error { t.Fatal("slept"); return nil }}
	var rl *RateLimited
	if err := c.Do(context.Background(), "GET", srv.URL, nil, nil, nil, false); !errors.As(err, &rl) || time.Until(rl.Until) < 6*time.Hour {
		t.Fatalf("first: %v", err)
	}
	if err := c.Do(context.Background(), "GET", srv.URL, nil, nil, nil, false); !errors.As(err, &rl) || calls != 1 {
		t.Fatalf("second: %v, %d calls", err, calls)
	}
	// another client of the same service waits too
	other := &Client{}
	if err := other.Do(context.Background(), "GET", srv.URL+"/x", nil, nil, nil, false); !errors.As(err, &rl) || calls != 1 {
		t.Fatalf("other client: %v, %d calls", err, calls)
	}
}

// A short one is still waited out.
func TestShortRetryAfter(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	slept := time.Duration(0)
	c := &Client{Sleep: func(_ context.Context, d time.Duration) error { slept += d; return nil }}
	if err := c.Do(context.Background(), "GET", srv.URL, nil, nil, nil, false); err != nil || slept != 3*time.Second {
		t.Fatalf("%v, slept %v", err, slept)
	}
}
