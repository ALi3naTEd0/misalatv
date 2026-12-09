package server

import (
	"errors"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// quiet says whether an error was already logged: a service's rate limit
// (asked to wait until a time) is logged once per wait, not on every try.
type quiet struct {
	mu     sync.Mutex
	logged map[string]time.Time
}

func (q *quiet) seen(key string, err error) bool {
	var rl *sink.RateLimited
	if !errors.As(err, &rl) {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.logged == nil {
		q.logged = map[string]time.Time{}
	}
	if q.logged[key].Equal(rl.Until) {
		return true
	}
	q.logged[key] = rl.Until
	return false
}
