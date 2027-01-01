package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
)

// The Plex app on the box publishes only a title ("Hope"). There are three
// ways to know which one it was:
//
//  1. Nothing connected: the identifier guesses (the newest film with that
//     name) and waits for you to confirm.
//  2. Your Plex account connected: every server it can play from (yours or
//     shared with you, here or far away) notes when your account last
//     played each item; the one played during the session is the answer.
//  3. Your own server linked on this computer: its history and live plays
//     too (plexOnBox, the importer).
//
// This file is level 2.

// plexAccount caches the servers your Plex account reaches.
type plexAccount struct {
	mu      sync.Mutex
	token   string
	at      time.Time
	servers []*plex.Client
	owned   []*plex.Client // of those, yours
}

// plexAccountToken is the token of your Plex sign-in: MiSalaTV's own, else
// the one the linked server uses (a sign-in also gave it).
func (s *Server) plexAccountToken() string {
	s.mu.Lock()
	dir := s.Config.TokenDir()
	px := s.plex
	s.mu.Unlock()
	if t, err := auth.Load(dir, "plex"); err == nil && t != nil && t.AccessToken != "" {
		return t.AccessToken
	}
	if px != nil {
		return px.Token
	}
	return ""
}

// plexAccountServers lists the servers your Plex account can play from,
// each with the token that account has there, asking plex.tv at most every
// half hour.
func (s *Server) plexAccountServers(ctx context.Context) []*plex.Client {
	tok := s.plexAccountToken()
	if tok == "" {
		return nil
	}
	a := &s.plexAcct
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token == tok && time.Since(a.at) < 30*time.Minute {
		return a.servers
	}
	clientID, err := s.installID(ctx)
	if err != nil {
		return a.servers
	}
	rs, err := plexResources(ctx, tok, clientID)
	if err != nil {
		s.Log.Warn("plex account", "err", err)
		a.at = time.Now().Add(-25 * time.Minute) // try again in five
		return a.servers
	}
	var out, owned []*plex.Client
	for _, r := range rs {
		if !strings.Contains(r.Provides, "server") || r.AccessToken == "" {
			continue
		}
		if u := plexReachable(ctx, r.ID, r.Connections); u != "" {
			c := &plex.Client{URL: u, Token: r.AccessToken}
			out = append(out, c)
			if r.Owned {
				owned = append(owned, c)
			}
		}
	}
	a.token, a.at, a.servers, a.owned = tok, time.Now(), out, owned
	s.Log.Info("plex account", "servers", len(out))
	return out
}

type plexResource struct {
	Name        string `json:"name"`
	Provides    string `json:"provides"`
	Owned       bool   `json:"owned"`
	ID          string `json:"clientIdentifier"`
	AccessToken string `json:"accessToken"`
	Connections []plexConnection
}

type plexConnection struct {
	URI   string `json:"uri"`
	Local bool   `json:"local"`
	Relay bool   `json:"relay"`
}

// plexResources is what plex.tv lists for an account: servers and players,
// with the token the account has on each.
func plexResources(ctx context.Context, token, clientID string) ([]plexResource, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://clients.plex.tv/api/v2/resources?includeHttps=1&includeRelay=1", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Token", token)
	req.Header.Set("X-Plex-Client-Identifier", clientID)
	req.Header.Set("X-Plex-Product", "MiSalaTV")
	res, err := plexHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not ask plex.tv for your servers: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plex.tv: %s", res.Status)
	}
	var rs []plexResource
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&rs); err != nil {
		return nil, fmt.Errorf("plex.tv: %w", err)
	}
	return rs, nil
}

// plexReachable is the first address where the server with this id answers:
// on this network, then direct over the internet, then through Plex's
// relay. Another server at a home address (a friend's 192.168.1.10 may be
// yours here) is not it, and must not get its token.
func plexReachable(ctx context.Context, id string, cs []plexConnection) string {
	for _, pass := range []func(plexConnection) bool{
		func(c plexConnection) bool { return c.Local && !c.Relay },
		func(c plexConnection) bool { return !c.Local && !c.Relay },
		func(c plexConnection) bool { return c.Relay },
	} {
		for _, c := range cs {
			if !pass(c) {
				continue
			}
			if got, err := plexIdentity(ctx, c.URI); err == nil && got == id {
				return c.URI
			}
		}
	}
	return ""
}

// plexAccountMatch is the item of a Plex session on the box, from your
// account's servers: the one item with that name that your account played
// during the session. nil = not connected, nothing, or more than one.
func (s *Server) plexAccountMatch(ctx context.Context, sess *model.Session) *model.Item {
	title := strings.TrimSpace(sess.Hint.Title)
	if !isPlexApp(sess.App.ID) || title == "" {
		return nil
	}
	servers := s.plexAccountServers(ctx)
	if len(servers) == 0 {
		return nil
	}
	end := time.Now()
	if sess.EndedAt != nil {
		end = *sess.EndedAt
	}
	from, to := sess.StartedAt.Add(-5*time.Minute), end.Add(5*time.Minute)
	var found []model.Identity
	for _, c := range servers {
		ids, err := c.Watching(ctx, title, from, to)
		if err != nil {
			continue // a far server that does not answer now: the others may
		}
	next:
		for _, id := range ids {
			for _, f := range found {
				if f.SameTitle(id) {
					continue next
				}
			}
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return s.plexItem(ctx, found[0])
}

// plexItem is the item for what a Plex server says was played, with the
// catalog's details when it has the TMDB ID.
func (s *Server) plexItem(ctx context.Context, id model.Identity) *model.Item {
	if s.Ident != nil && id.TMDB != 0 {
		kind := identify.Movie
		if id.Kind == model.KindEpisode {
			kind = identify.Show
		}
		if it, err := s.Ident.Item(ctx, kind, id.TMDB, id.Season, id.Episode); err == nil {
			return &it
		}
	}
	return &model.Item{Identity: id}
}

// plexAccountLoop looks again, every two minutes, at the last half day's
// Plex sessions on the box that are unidentified or only guessed: your
// account's servers note the play as it goes and when it ends.
func (s *Server) plexAccountLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
		if s.plexAccountToken() == "" {
			continue
		}
		list, err := s.Store.Unsure(ctx, plexApps, time.Now().Add(-12*time.Hour))
		if err != nil {
			s.Log.Warn("plex account", "err", err)
			continue
		}
		for _, sess := range list {
			it := s.plexAccountMatch(ctx, sess)
			if it == nil {
				continue
			}
			if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
				s.Log.Warn("identify", "session", sess.ID, "err", err)
				continue
			}
			s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "plex account")
		}
	}
}

// inPlex is what your own Plex server has, by TMDB ID: on your list it is
// already yours. Your linked server, else the ones your account owns;
// servers shared with you are not yours to keep.
func (s *Server) inPlex(ctx context.Context) map[string]bool {
	s.mu.Lock()
	px := s.plex
	s.mu.Unlock()
	var servers []*plex.Client
	if px != nil {
		servers = []*plex.Client{px}
	} else if s.plexAccountServers(ctx) != nil {
		s.plexAcct.mu.Lock()
		servers = s.plexAcct.owned
		s.plexAcct.mu.Unlock()
	}
	out := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lib, err := c.Library(ctx)
			if err != nil {
				s.Log.Warn("your list: plex library", "server", c.URL, "err", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for k := range lib {
				out[k] = true
			}
		}()
	}
	wg.Wait()
	return out
}
