// Package mobile runs MiSalaTV inside its Android TV app (gomobile bind):
// the same engine, database and dashboard as on a computer, with the TV
// itself as a device whose state the app reports (no ADB).
package mobile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	_ "time/tzdata" // Android keeps its zones where Go does not look

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/server"
	"github.com/ALi3naTEd0/misalatv/internal/source/androidtv"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Listen is where the dashboard answers: the whole home network, so the
// phone opens it (each new device is let in once, with a code).
const Listen = "0.0.0.0:7791"

var (
	listen = Listen // tests use another port
	mu     sync.Mutex
	srv    *server.Server
	st     *store.Store
	cancel context.CancelFunc
	done   chan struct{}
)

// zoneOnce sets the TV's time zone once per process.
var zoneOnce sync.Once

// Start runs MiSalaTV with its data in dataDir. zone is the TV's time zone
// (persist.sys.timezone, like America/Mexico_City); version is the app's.
func Start(dataDir, zone, version string) error {
	mu.Lock()
	defer mu.Unlock()
	if srv != nil {
		return nil
	}
	// once per process: what runs from an earlier start (a network scan)
	// may still read the clock
	zoneOnce.Do(func() {
		if loc, err := time.LoadLocation(zone); zone != "" && err == nil {
			time.Local = loc
			os.Setenv("TZ", zone) // the country comes from it (config.Country)
		}
	})
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfgPath := filepath.Join(dataDir, "config.toml")
	cfg, _, err := config.LoadOrDefault(cfgPath)
	if err != nil {
		return err
	}
	if !hasLocal(cfg) {
		cfg.Devices = append(cfg.Devices, config.Device{Kind: "local", Name: "This TV", Host: "this-tv"})
		if err := cfg.Save(cfgPath); err != nil {
			return err
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	s, err := store.Open(ctx, filepath.Join(dataDir, "misalatv.db"))
	if err != nil {
		stop()
		return err
	}
	sv := server.New(cfg, s, log)
	sv.DataDir, sv.Version, sv.ConfigPath, sv.Listen = dataDir, version, cfgPath, listen
	// Other apps on the TV reach 127.0.0.1 too: the owner is whoever can
	// read this key, kept in the app's own storage (Home sends it).
	key, err := localKey(dataDir)
	if err != nil {
		stop()
		s.Close()
		return err
	}
	sv.LocalKey = key
	srv, st, cancel, done = sv, s, stop, make(chan struct{})
	go func(d chan struct{}) {
		defer close(d)
		if err := sv.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("misala.tv stopped", "err", err)
		}
	}(done)
	return nil
}

func hasLocal(cfg *config.Config) bool {
	for _, d := range cfg.Devices {
		if d.Kind == "local" {
			return true
		}
	}
	return false
}

// Report hands over the TV's state, as JSON in the shape of
// androidtv.Snapshot; ignored before Start or when it does not parse.
func Report(snapshot string) {
	mu.Lock()
	sv := srv
	mu.Unlock()
	if sv == nil {
		return
	}
	var snap androidtv.Snapshot
	if json.Unmarshal([]byte(snapshot), &snap) == nil {
		sv.ReportLocal(snap)
	}
}

// Stop ends MiSalaTV and closes its database.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if srv == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
	st.Close()
	srv, st = nil, nil
}

// LocalKeyFile is the key the TV app sends to its own engine
// (X-MiSalaTV-Local), in the engine's data folder (the app's storage).
const LocalKeyFile = "local.key"

// localKey reads the key in dataDir, making it on first start.
func localKey(dataDir string) (string, error) {
	p := filepath.Join(dataDir, LocalKeyFile)
	if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
		return string(b), nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	k := hex.EncodeToString(b)
	if err := os.WriteFile(p, []byte(k), 0o600); err != nil {
		return "", err
	}
	return k, nil
}
