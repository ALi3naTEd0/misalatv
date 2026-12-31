package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// storeSettings keeps the misala.tv link in your settings.
type storeSettings struct{ st *store.Store }

func (s storeSettings) Get(ctx context.Context, k string) string {
	v, _ := s.st.Setting(ctx, store.LocalUserID, k, "")
	return v
}
func (s storeSettings) Set(ctx context.Context, k, v string) error {
	return s.st.SetSetting(ctx, store.LocalUserID, k, v)
}
func (s storeSettings) Delete(ctx context.Context, k string) error {
	return s.st.DeleteSetting(ctx, store.LocalUserID, k)
}

// cloudLink is this MiSalaTV's link to a misala.tv account; it checks in
// while the server runs.
func (s *Server) cloudLink(ctx context.Context, wg *sync.WaitGroup) *cloud.Link {
	name, _ := os.Hostname()
	if name == "" {
		name = "misala.tv"
	}
	dir := s.DataDir
	if dir == "" {
		dir = "."
	}
	l := &cloud.Link{URL: strings.TrimRight(s.Config.CloudURL, "/"), DataDir: dir, Name: name, Version: s.Version,
		Settings: storeSettings{s.Store}, Log: s.Log.With("part", "cloud")}
	wg.Add(1)
	go func() {
		defer wg.Done()
		l.Run(ctx)
	}()
	return l
}

// cloudRelay keeps this MiSalaTV reachable from misala.tv while linked:
// requests from there are answered by h, the dashboard without the remote
// access gate (misala.tv already checked it is your account). h must check
// what comes with no account by itself: the browser extension's calls do,
// and the phone's widget goes through awayGate.
func cloudRelay(ctx context.Context, wg *sync.WaitGroup, l *cloud.Link, h http.Handler) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		l.Relay(ctx, h)
	}()
}

// cloudRoutes: Settings → misala.tv. Linking and unlinking are for this
// computer or an approved device, like the rest of Settings.
func cloudRoutes(mux *http.ServeMux, l *cloud.Link) {
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/cloud", func(w http.ResponseWriter, r *http.Request) {
		reply(w, l.State(r.Context()))
	})
	mux.HandleFunc("POST /api/v1/cloud/link", func(w http.ResponseWriter, r *http.Request) {
		st, err := l.Start(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		reply(w, st)
	})
	mux.HandleFunc("PUT /api/v1/cloud/name", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := l.Rename(r.Context(), b.Name); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, l.State(r.Context()))
	})
	mux.HandleFunc("DELETE /api/v1/cloud", func(w http.ResponseWriter, r *http.Request) {
		if err := l.Unlink(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		reply(w, l.State(r.Context()))
	})
}
