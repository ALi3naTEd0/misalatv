package server

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
)

// runsUnder is what a device added now runs under, or an error before the
// server starts.
func (s *Server) runsUnder() (context.Context, *sync.WaitGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runCtx == nil {
		return nil, nil, errors.New("the server is not running")
	}
	return s.runCtx, s.wg, nil
}

// changeDevices changes the devices of the settings and writes them, one
// change at a time: two devices linked at once must both stay. change gets
// a copy; when it fails, or the file cannot be written, nothing changes.
func (s *Server) changeDevices(change func([]config.Device) ([]config.Device, error)) error {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.mu.Lock()
	cfg := *s.Config
	s.mu.Unlock()
	old := cfg.Devices
	devs, err := change(slices.Clone(old))
	if err != nil {
		return err
	}
	if slices.Equal(devs, old) {
		return nil
	}
	cfg.Devices = devs
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return fmt.Errorf("could not save the settings: %w", err)
		}
	}
	s.mu.Lock()
	s.Config.Devices = devs
	s.mu.Unlock()
	return nil
}

func (s *Server) addToConfig(d config.Device) error {
	return s.changeDevices(func(devs []config.Device) ([]config.Device, error) { return append(devs, d), nil })
}

func (s *Server) dropFromConfig(drop func(config.Device) bool) error {
	return s.changeDevices(func(devs []config.Device) ([]config.Device, error) { return slices.DeleteFunc(devs, drop), nil })
}

// notAdded is an error when a device with d's address or name is there.
func notAdded(devs []config.Device, d config.Device) error {
	for _, have := range devs {
		if have.Host == d.Host || strings.EqualFold(have.Name, d.Name) {
			return fmt.Errorf("%s (%s) is already added", have.Name, have.Host)
		}
	}
	return nil
}

// freeName is name, or "name 2" when a device already has it.
func freeName(devs []config.Device, name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(devs, func(d config.Device) bool { return strings.EqualFold(d.Name, n) })
	}
	free := name
	for n := 2; taken(free); n++ {
		free = fmt.Sprintf("%s %d", name, n)
	}
	return free
}

// restartSoon restarts MiSalaTV once the answer has reached the dashboard.
func (s *Server) restartSoon() {
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			s.Restart()
		}()
	}
}
