package server

import (
	"context"
	"fmt"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/deliver"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// forgetPlayback drops the progress Trakt (or another destination) keeps
// for a hidden session's items. It waits a little first: a Live update sent
// just before the scrobbler saw the session hidden would put it back.
func (s *Server) forgetPlayback(sinks []sink.Sink, items []model.Item) {
	time.Sleep(10 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, sk := range sinks {
		f, ok := sk.(sink.PlaybackForgetter)
		if !ok {
			continue
		}
		for _, it := range items {
			if it.TMDB == 0 && it.IMDb == "" {
				continue
			}
			if err := f.ForgetPlayback(ctx, it); err != nil {
				s.Log.Warn("progress of a hidden session", "destination", sk.Name(), "title", it.Title, "err", err)
			} else {
				s.Log.Info("progress of a hidden session removed", "destination", sk.Name(), "title", it.Title)
			}
		}
	}
}

// deliverLoop checks and sends to the destinations every half minute, so a
// finished viewing reaches Trakt and Simkl right after it ends.
func (s *Server) deliverLoop(ctx context.Context, d *deliver.Deliverer) {
	if d.ReadOnly {
		s.Log.Info("destinations are read-only: checking, never sending")
	}
	asked := map[int64]time.Time{}
	var q quiet
	for {
		s.fillRuntimes(ctx, asked)
		rep, err := d.Run(ctx)
		if err != nil && ctx.Err() == nil {
			errs := []error{err}
			if j, ok := err.(interface{ Unwrap() []error }); ok {
				errs = j.Unwrap() // one per destination
			}
			for i, e := range errs {
				if !q.seen(fmt.Sprint("deliveries", i), e) {
					s.Log.Warn("deliveries", "err", e)
				}
			}
		}
		for name, counts := range rep {
			s.Log.Info("deliveries", "to", name, "result", counts)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}
