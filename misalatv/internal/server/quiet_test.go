package server

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

func TestQuiet(t *testing.T) {
	var q quiet
	until := time.Now().Add(time.Hour)
	rl := fmt.Errorf("simkl: %w", &sink.RateLimited{Until: until})
	if q.seen("simkl", rl) || !q.seen("simkl", rl) {
		t.Error("a rate limit is logged once per wait")
	}
	if q.seen("simkl", &sink.RateLimited{Until: until.Add(time.Hour)}) {
		t.Error("a new wait is logged")
	}
	if q.seen("trakt", errors.New("HTTP 500")) || q.seen("trakt", errors.New("HTTP 500")) {
		t.Error("other errors are always logged")
	}
}
