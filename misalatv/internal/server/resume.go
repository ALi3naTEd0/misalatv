package server

import (
	"context"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// resumeSlack is how far apart where one session stopped and where another
// started may be and still be the same title picked up again.
const resumeSlack = 3 * time.Minute

// ResumeLookback is how long a title may sit half-watched and still be
// recognized when it is picked up again.
const ResumeLookback = 120 * 24 * time.Hour

// identifyByPosition identifies sessions of apps that say nothing about the
// title (Netflix, Prime Video) from the sessions around them, whatever was
// watched in between and on any TV:
//   - backwards: a session that starts mid-title (and pickedUp agrees) is
//     the title of the earlier sessions that stopped there;
//   - forwards: a session that ended mid-title is the title of the later
//     sessions that started there.
//
// Only when all those sessions were the same title; two titles at the same
// minute stay for the picker. sure, when given, has the last word on a title picked
// up again: it gets the session and the earlier one it seems to continue.
// Identified sessions are added to used.
func (s *Server) identifyByPosition(ctx context.Context, apps []string, pending []*model.Session, used map[int64]bool, by string, pickedUp func(*model.Session) bool, sure func(sess, earlier *model.Session) bool) (int, error) {
	n := 0
	for _, sess := range pending {
		if used[sess.ID] || sess.Position == nil {
			continue
		}
		var cands []*model.Session
		var err error
		if start := *sess.Position - sess.Played; start >= resumeSlack && pickedUp(sess) {
			cands, err = s.Store.StoppedNear(ctx, sess.UserID, apps, start, resumeSlack, sess.StartedAt.Add(-ResumeLookback), sess.StartedAt)
			if len(cands) > 0 && sure != nil {
				if it, _ := s.sameTitle(ctx, cands); it != nil && !sure(sess, cands[0]) {
					continue
				}
			}
		}
		if err == nil && len(cands) == 0 && sess.EndedAt != nil && *sess.Position >= resumeSlack {
			cands, err = s.Store.StartedNear(ctx, sess.UserID, apps, *sess.Position, resumeSlack, sess.StartedAt, sess.StartedAt.Add(ResumeLookback))
		}
		if err != nil {
			return n, err
		}
		it, from := s.sameTitle(ctx, cands)
		if it == nil {
			continue
		}
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return n, err
		}
		used[sess.ID] = true
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", by, "from", from)
		n++
	}
	return n, nil
}

// sameTitle is the one title all these sessions were (each a single,
// confirmed item), ready to identify another session with, and the newest
// of them; nil when there are none or they disagree.
func (s *Server) sameTitle(ctx context.Context, sessions []*model.Session) (*model.Item, int64) {
	var it *model.Item
	var from int64
	for _, c := range sessions {
		items, err := s.Store.Items(ctx, c.ID)
		if err != nil || len(items) != 1 || items[0].Guessed {
			return nil, 0
		}
		if it == nil {
			cp := items[0]
			it, from = &cp, c.ID
		} else if !it.Identity.SameTitle(items[0].Identity) {
			return nil, 0
		}
	}
	if it != nil {
		it.ID, it.SessionID, it.ReplacedAt = 0, 0, nil
	}
	return it, from
}
