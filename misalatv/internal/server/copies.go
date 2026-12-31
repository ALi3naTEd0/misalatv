package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// cloudCopies is the daily copy of the history in your account, off until
// you turn it on in Settings → Backup.
func (s *Server) cloudCopies(ctx context.Context, wg *sync.WaitGroup, l *cloud.Link) *cloud.Copies {
	c := &cloud.Copies{Link: l, Snapshot: func(ctx context.Context, w io.Writer) error {
		return s.Store.Backup(ctx, s.DataDir, w)
	}}
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.Run(ctx)
	}()
	return c
}

// away says a request came through misala.tv. The recovery code is never
// shown or typed that way: misala.tv would see it pass.
func away(r *http.Request) bool { return strings.HasPrefix(r.RemoteAddr, "relay") }

const onlyHome = "Only at home: open misala.tv on its computer or on your Wi-Fi. That way your recovery code never goes through the internet."

// copyRoutes: port is the dashboard's own, on this computer.
func (s *Server) copyRoutes(mux *http.ServeMux, c *cloud.Copies, port string) {
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(v)
	}
	state := func(w http.ResponseWriter, r *http.Request) {
		out := struct {
			cloud.CopyState
			Away bool   `json:"away,omitempty"`
			Home string `json:"home,omitempty"` // where to go for the code
		}{CopyState: c.State(r.Context()), Away: away(r)}
		if out.Away {
			out.Home = "http://127.0.0.1:" + port
		}
		reply(w, out)
	}
	// did answers with the state, or says what went wrong
	did := func(w http.ResponseWriter, r *http.Request, err error, status int) {
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		state(w, r)
	}
	mux.HandleFunc("GET /api/v1/cloud/copy", state)
	mux.HandleFunc("PUT /api/v1/cloud/copy", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if b.On {
			did(w, r, c.TurnOn(r.Context()), http.StatusConflict)
			return
		}
		did(w, r, c.TurnOff(r.Context()), http.StatusInternalServerError)
	})
	mux.HandleFunc("DELETE /api/v1/cloud/copy", func(w http.ResponseWriter, r *http.Request) {
		did(w, r, c.DeleteAll(r.Context()), http.StatusBadGateway)
	})
	mux.HandleFunc("POST /api/v1/cloud/copy/now", func(w http.ResponseWriter, r *http.Request) {
		did(w, r, c.Now(r.Context()), http.StatusBadGateway)
	})
	mux.HandleFunc("POST /api/v1/cloud/copy/code", func(w http.ResponseWriter, r *http.Request) {
		if away(r) {
			http.Error(w, onlyHome, http.StatusForbidden)
			return
		}
		code, err := c.Code(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		reply(w, map[string]string{"code": code})
	})
	mux.HandleFunc("GET /api/v1/cloud/copies", func(w http.ResponseWriter, r *http.Request) {
		list, err := c.List(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		reply(w, map[string]any{"copies": list})
	})
	mux.HandleFunc("DELETE /api/v1/cloud/copies/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "all" { // that is DELETE cloud/copy, which also turns them off
			http.NotFound(w, r)
			return
		}
		did(w, r, c.Delete(r.Context(), r.PathValue("id")), http.StatusBadGateway)
	})
	mux.HandleFunc("POST /api/v1/cloud/copies/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
		if away(r) {
			http.Error(w, onlyHome, http.StatusForbidden)
			return
		}
		var b struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.restoreCopy(r.Context(), c, r.PathValue("id"), b.Code); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, map[string]bool{"ok": true})
	})
}

// restoreCopy brings a copy from the account, opens it with the code and
// restores it as a backup file would be.
func (s *Server) restoreCopy(ctx context.Context, c *cloud.Copies, id, code string) error {
	f, err := os.CreateTemp(s.DataDir, ".misalatv-restore-*.db")
	if err != nil {
		return err
	}
	path := f.Name()
	owned := false
	defer func() {
		os.Remove(path + "-wal")
		os.Remove(path + "-shm")
		if !owned {
			os.Remove(path)
		}
	}()
	err = c.Fetch(ctx, id, code, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	switch err := store.CheckBackup(ctx, path); {
	case errors.Is(err, store.ErrTooNew):
		return errors.New("this copy is from a newer misala.tv: update misala.tv first")
	case err != nil:
		return cloud.ErrDamaged
	}
	owned = true
	return s.RestoreBackup(ctx, path)
}
