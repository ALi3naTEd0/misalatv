package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/discover"
	"github.com/ALi3naTEd0/misalatv/internal/engine"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// startDevice records a device and starts listening to it.
func (s *Server) startDevice(ctx context.Context, wg *sync.WaitGroup, d config.Device) error {
	user := store.LocalUserID
	if d.Test {
		user = store.TestUserID
	}
	if err := s.Store.MoveDevice(ctx, d.Kind, d.Name, user); err != nil {
		return err
	}
	id, err := s.Store.EnsureDevice(ctx, user, d.Kind, d.Name, d.Host)
	if err != nil {
		return err
	}
	tr, err := engine.NewTracker(ctx, s.Store, engine.Device{ID: id, TitleMediaIDs: true},
		engine.Config{}, time.Now(), s.Log.With("device", d.Name))
	if err != nil {
		return err
	}
	if !d.Test {
		tr.Sinks = s.Config.Sinks // a test device's titles go nowhere
	}
	if s.Ident != nil {
		tr.Next = s.Ident.Next
		tr.Fit = s.Ident.Fit
	}
	s.mu.Lock()
	s.trackers = append(s.trackers, deviceTracker{id: id, host: hostOnly(d.Host), kind: d.Kind, name: d.Name, keyFile: d.KeyFile, test: d.Test, tr: tr})
	s.mu.Unlock()
	src := s.source(d, id)
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.follow(ctx, d.Name, src, tr)
	}()
	return nil
}

// otherDevice says whether host is where another of the settings' devices
// is: a moved device never takes a neighbour's address.
func (s *Server) otherDevice(name, host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		h := d.Host
		if hh, _, err := net.SplitHostPort(h); err == nil {
			h = hh
		}
		if d.Name != name && h == host {
			return true
		}
	}
	return false
}

// deviceMoved saves where a device is now and its hardware identity, so the
// next start goes straight there (the router changes addresses on its own).
func (s *Server) deviceMoved(kind, name, host, hwid string) {
	s.mu.Lock()
	changed, user := false, store.LocalUserID
	for i := range s.Config.Devices {
		d := &s.Config.Devices[i]
		if d.Kind != kind || d.Name != name {
			continue
		}
		if d.Test {
			user = store.TestUserID
		}
		if d.Host != host || d.ID != hwid {
			d.Host, d.ID, changed = host, hwid, true
		}
	}
	cfg := *s.Config
	s.mu.Unlock()
	if !changed {
		return
	}
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			s.Log.Warn("could not save the device's new address", "device", name, "err", err)
		}
	}
	if err := s.Store.SetDeviceAddress(context.Background(), user, kind, name, host); err != nil {
		s.Log.Warn("could not record the device's new address", "device", name, "err", err)
	}
	s.Log.Info("device address saved", "device", name, "host", host, "id", hwid)
}

func (s *Server) deviceTrackers() []deviceTracker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]deviceTracker(nil), s.trackers...)
}

var reHost = regexp.MustCompile(`^[A-Za-z0-9.\-:\[\]]{1,255}$`)

// AddDevice starts listening to a new TV or box and saves it in the
// settings. The box asks to accept the connection the first time ("Allow
// network debugging?").
func (s *Server) AddDevice(ctx context.Context, kind, host, name string) (int64, error) {
	host, name = strings.TrimSpace(host), strings.TrimSpace(name)
	if kind != "androidtv" {
		return 0, errors.New("kind must be androidtv")
	}
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	if !reHost.MatchString(host) || h == "" {
		return 0, errors.New("write the IP address the TV shows in its network settings")
	}
	if name == "" {
		name = "Android TV"
	}
	if len([]rune(name)) > 60 {
		return 0, errors.New("names are up to 60 characters")
	}
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return 0, errors.New("the server is not running")
	}
	for _, d := range s.Config.Devices {
		if d.Host == host || strings.EqualFold(d.Name, name) {
			s.mu.Unlock()
			return 0, fmt.Errorf("%s (%s) is already added", d.Name, d.Host)
		}
	}
	d := config.Device{Kind: kind, Name: name, Host: host, KeyFile: s.keyFile(kind, h)}
	s.Config.Devices = append(s.Config.Devices, d)
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return 0, fmt.Errorf("could not save the settings: %w", err)
		}
	}
	if err := s.startDevice(runCtx, wg, d); err != nil {
		return 0, err
	}
	s.Log.Info("device added from the dashboard", "kind", kind, "name", name, "host", host)
	return s.Store.EnsureDevice(ctx, store.LocalUserID, kind, name, host)
}

// SetDeviceTest puts a device in test mode or takes it out. In test mode
// what it plays is kept apart, with its sessions, in the test profile: it
// is not sent to Trakt or Simkl, not shown on Discord and not in your
// history or stats. MiSalaTV restarts to listen to it the new way.
func (s *Server) SetDeviceTest(ctx context.Context, id int64, test bool) error {
	var kind, name string
	for _, t := range s.deviceTrackers() {
		if t.id == id {
			kind, name = t.kind, t.name
		}
	}
	if name == "" {
		return errors.New("that device is not one misala.tv listens to")
	}
	s.mu.Lock()
	for i := range s.Config.Devices {
		if d := &s.Config.Devices[i]; d.Kind == kind && d.Name == name {
			d.Test = test
		}
	}
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return fmt.Errorf("could not save the settings: %w", err)
		}
	}
	to := store.LocalUserID
	if test {
		to = store.TestUserID
	}
	if err := s.Store.MoveDevice(ctx, kind, name, to); err != nil {
		return err
	}
	s.Log.Info("device test mode changed", "device", name, "test", test)
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond) // let the answer reach the dashboard
			s.Restart()
		}()
	}
	return nil
}

// UnlinkApp ends the link of MiSalaTV's app on the device id: its token
// stops working at once; the app asks to link again with a code.
func (s *Server) UnlinkApp(ctx context.Context, id int64) error {
	for _, t := range s.deviceTrackers() {
		if t.id == id {
			if !s.tvAppLinked(t.name) {
				return errors.New("no app is linked on " + t.name)
			}
			if err := s.unlinkApp(ctx, t.name); err != nil {
				return err
			}
			s.Log.Info("app unlinked from the dashboard", "device", t.name)
			return nil
		}
	}
	return errors.New("that device is not one misala.tv listens to")
}

// RemoveBrowser unlinks a browser: its token stops working and it leaves
// Your devices. What it played stays in your history. (A TV is not
// removed this way: it would be found again on the network.) MiSalaTV
// restarts to stop listening to it.
func (s *Server) RemoveBrowser(ctx context.Context, id int64) error {
	var name string
	keep := map[string]bool{} // the other browsers' models
	for _, t := range s.deviceTrackers() {
		if t.id == id {
			if t.kind != "browser" {
				return errors.New("only a browser can be removed here")
			}
			name = t.name
		} else if t.kind == "browser" {
			keep[t.host] = true
		}
	}
	if name == "" {
		return errors.New("that device is not one misala.tv listens to")
	}
	s.mu.Lock()
	s.Config.Devices = slices.DeleteFunc(s.Config.Devices, func(d config.Device) bool { return d.Kind == "browser" && d.Name == name })
	cfg := *s.Config
	s.mu.Unlock()
	if s.ConfigPath != "" {
		if err := cfg.Save(s.ConfigPath); err != nil {
			return fmt.Errorf("could not save the settings: %w", err)
		}
	}
	s.browserMu.Lock()
	toks := s.browserTokens(ctx)
	for h, n := range toks {
		if n == name {
			delete(toks, h)
		}
	}
	b, _ := json.Marshal(toks)
	err := s.Store.SetSetting(ctx, store.LocalUserID, browsersSetting, string(b))
	s.browserMu.Unlock()
	if err != nil {
		return err
	}
	// its model goes too (and any left by browsers removed before)
	s.mu.Lock()
	n := len(s.models)
	maps.DeleteFunc(s.models, func(h, _ string) bool { return strings.HasPrefix(h, "browser-") && !keep[h] })
	b, _ = json.MarshalIndent(s.models, "", " ")
	changed := len(s.models) != n
	s.mu.Unlock()
	if changed && s.DataDir != "" {
		_ = os.WriteFile(filepath.Join(s.DataDir, "models.json"), b, 0o600)
	}
	s.Log.Info("browser removed", "name", name)
	if s.Restart != nil {
		go func() {
			time.Sleep(300 * time.Millisecond) // let the answer reach the dashboard
			s.Restart()
		}()
	}
	return nil
}

// keyFile is where a new device's pairing key goes: a key of its own for
// each Android TV added. A key a box already trusts is never used on an
// address someone typed in: a host there could pass what MiSalaTV signs
// on to that box. A new box asks "Allow debugging?" once, as always.
func (s *Server) keyFile(kind, host string) string {
	dir := s.DataDir
	if dir == "" {
		dir = "."
	}
	safe := strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return r
		}
		return '_'
	}, host)
	return filepath.Join(dir, "adbkey-"+safe)
}

func (s *Server) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runCtx != nil
}

// DeviceStates says what each device is doing now, by device id.
func (s *Server) DeviceStates() map[int64]api.DeviceState {
	out := map[int64]api.DeviceState{}
	// a device that recorded sessions before was paired: no answer now means off
	paired, _ := s.Store.DevicesWithSessions(context.Background())
	for _, d := range s.deviceTrackers() {
		o, _ := d.tr.Last()
		st := api.DeviceState{State: "waiting"}
		if paired[d.id] || d.kind == "browser" || d.kind == "player" { // a browser has nothing to accept: linked is paired
			st.State = "off"
		}
		if !o.At.IsZero() {
			st.State, st.Since = string(o.State), o.At
			if o.App.Name != "" && (o.State == model.StatePlaying || o.State == model.StatePaused) {
				st.App = o.App.Name
			}
		}
		st.Model = s.modelOf(d.host)
		st.AppLinked = s.tvAppLinked(d.name)
		if st.AppLinked || d.kind == "browser" {
			st.AppVersion = s.versionOf(d.id)
		}
		out[d.id] = st
	}
	return out
}

// Scan finds TVs and boxes on the network, marking the ones already added.
func (s *Server) Scan(ctx context.Context) ([]api.FoundDevice, error) {
	found, err := discover.Scan(ctx, 0)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	have := addedBoxes(s.Config.Devices)
	s.mu.Unlock()
	out := make([]api.FoundDevice, 0, len(found))
	for _, f := range found {
		out = append(out, api.FoundDevice{Found: f, AddedAs: have[f.Host]})
	}
	return out, nil
}

// addedBoxes are the names of the boxes and TVs already added, by address.
// Kodi on a box has the box's address and is not the box.
func addedBoxes(devices []config.Device) map[string]string {
	have := map[string]string{}
	for _, d := range devices {
		if d.Kind != "androidtv" {
			continue
		}
		h := d.Host
		if hh, _, err := net.SplitHostPort(h); err == nil {
			h = hh
		}
		have[h] = d.Name
	}
	return have
}

// connectState is Connect Netflix as the dashboard follows it.
type connectState struct {
	mu      sync.Mutex
	running bool
	picking bool // choosing the profile in the window (Prime)
	message string
	err     string
}

// ConnectNetflix opens MiSalaTV's own browser window to sign in to Netflix
// (or none, if it is still signed in) and saves the session; it returns at
// once and the dashboard follows NetflixStatus.
func (s *Server) ConnectNetflix() error {
	c := &s.connect
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return nil
	}
	c.running, c.message, c.err = true, "Opening Netflix…", ""
	dir := s.DataDir
	s.mu.Lock()
	base := s.runCtx
	s.mu.Unlock()
	if base == nil {
		base = context.Background()
	}
	go func() {
		ctx, cancel := context.WithTimeout(base, 15*time.Minute)
		defer cancel()
		p, err := netflix.Connect(ctx, filepath.Join(dir, "netflix-browser"), netflix.SessionPath(dir), func(msg string) {
			c.mu.Lock()
			c.message = msg
			c.mu.Unlock()
		})
		c.mu.Lock()
		defer c.mu.Unlock()
		c.running = false
		if err != nil {
			c.err = err.Error()
			return
		}
		c.message = "Connected as " + p.Name
	}()
	return nil
}

// NetflixStatus says whether Netflix is connected and how a connect goes.
func (s *Server) NetflixStatus(ctx context.Context) api.NetflixStatus {
	c := &s.connect
	c.mu.Lock()
	st := api.NetflixStatus{Enabled: s.Config.Netflix, Connecting: c.running, Message: c.message, Error: c.err}
	c.mu.Unlock()
	if saved, err := netflix.LoadSaved(netflix.SessionPath(s.DataDir)); err == nil {
		st.Saved = true
		st.SavedAt = &saved.SavedAt
	}
	if s.nf != nil && st.Saved && !st.Connecting {
		pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if p, err := s.nf.Profile(pctx); err == nil {
			st.Profile = p.Name
		} else if !st.Connecting && st.Error == "" {
			st.Error = "The saved Netflix session no longer works: connect again"
		}
	}
	return st
}

// ConnectPrime opens MiSalaTV's own browser window to sign in to Prime
// Video (or none, if it is still signed in) and saves the session; it
// returns at once and the dashboard follows PrimeStatus.
func (s *Server) ConnectPrime(pick bool) error {
	c := &s.primeConn
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return nil
	}
	c.running, c.message, c.err = true, "Opening Prime Video…", ""
	c.picking = pick
	dir := s.DataDir
	s.mu.Lock()
	base := s.runCtx
	s.mu.Unlock()
	if base == nil {
		base = context.Background()
	}
	go func() {
		ctx, cancel := context.WithTimeout(base, 15*time.Minute)
		defer cancel()
		err := prime.Connect(ctx, filepath.Join(dir, "prime-browser"), prime.SessionPath(dir), pick, func(msg string) {
			c.mu.Lock()
			c.message = msg
			c.mu.Unlock()
		}, s.Log.With("part", "prime").Info)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.running = false
		if err != nil {
			c.err = err.Error()
			return
		}
		s.Log.Info("Prime Video connected", "amazon_sites", prime.SavedSites(prime.SessionPath(dir)))
		c.message = "Connected"
		s.primeKick() // read the history as soon as pacing allows
	}()
	return nil
}

// PrimeStatus says whether Prime Video is connected and how a connect goes,
// from what the identify loop last read, or what the connect saw. It asks
// Amazon itself only for a session whose history never opened: looking at
// Settings after a restart asked each time, for nothing.
func (s *Server) PrimeStatus(ctx context.Context) api.PrimeStatus {
	c := &s.primeConn
	c.mu.Lock()
	st := api.PrimeStatus{Connecting: c.running, Picking: c.running && c.picking, Message: c.message, Error: c.err}
	c.mu.Unlock()
	saved, err := prime.LoadSaved(prime.SessionPath(s.DataDir))
	if err != nil {
		return st
	}
	st.Saved, st.SavedAt, st.Profile, st.Confirmed = true, &saved.SavedAt, saved.Profile, saved.Confirmed
	pc := s.primeClient()
	if st.Connecting || pc == nil {
		return st
	}
	active, profiles, lastRead, read := pc.Last()
	opened := saved.Profile != "" // its history opened when connecting
	if !read && !opened && s.primeAllowed() {
		// never read yet: once, paced
		pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_, err := pc.HistoryPaced(pctx)
		cancel()
		if !errors.Is(err, prime.ErrTooSoon) {
			s.primeNote(err)
		}
		active, profiles, lastRead, _ = pc.Last()
	}
	if len(profiles) == 0 { // not read since a restart: what the connect saw
		active, profiles = saved.Profile, saved.Profiles
	}
	st.Unmatched = s.primeUnmatched(ctx, lastRead)
	if !lastRead.IsZero() {
		st.LastRead = &lastRead
	}
	next := pc.NextRead()
	allowed := s.primeAllowed()
	s.pv.mu.Lock()
	s.pv.active, s.pv.profiles = active, profiles
	s.pv.mu.Unlock()
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	st.Profiles, st.Reading = s.pv.profiles, s.pv.active
	if s.pv.nextLoop.After(next) {
		next = s.pv.nextLoop
	}
	if allowed && next.After(time.Now()) {
		st.NextRead = &next
	}
	if w := s.pv.waitUntil; errors.Is(s.pv.err, prime.ErrRefused) && w.After(time.Now()) {
		st.WaitUntil = &w
	}
	switch {
	case s.pv.err == nil:
		st.Works = opened || !s.pv.checked.IsZero()
	case errors.Is(s.pv.err, prime.ErrSignedOut) && time.Now().After(s.pv.reopenAfter):
		st.Resting = true // nothing for you to do (reopenPrime)
	case st.Error == "":
		st.Error = friendlyPrime(s.pv.err)
	}
	return st
}

func friendlyPrime(err error) string {
	switch {
	case errors.Is(err, prime.ErrSignedOut):
		return "Amazon signed this session out: connect Prime Video again. A window opens on the computer with misala.tv, and often closes by itself without asking for your password"
	case errors.Is(err, prime.ErrRefused):
		return "Amazon is refusing requests for now; misala.tv waits 10–30 min before asking again (nothing is lost: what you watch meanwhile is matched then)"
	}
	return err.Error()
}

// ConfirmPrimeProfile records that the profile MiSalaTV reads is the one
// used on the TV. No request to Amazon.
func (s *Server) ConfirmPrimeProfile() error {
	return prime.Confirm(prime.SessionPath(s.DataDir))
}

// primeUnmatched counts Prime sessions on the TV that ended a while before
// the last read of the history and are not in it: the TV likely uses
// another profile than the one MiSalaTV reads. Only sessions with some
// minutes played count (Prime lists a title a few minutes in).
func (s *Server) primeUnmatched(ctx context.Context, lastRead time.Time) int {
	if lastRead.IsZero() {
		return 0
	}
	pending, err := s.Store.Unidentified(ctx, prime.Apps, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return 0
	}
	n := 0
	for _, p := range pending {
		if p.EndedAt != nil && p.Played >= 5*time.Minute && p.LastPlayAt.Before(lastRead.Add(-10*time.Minute)) {
			n++
		}
	}
	return n
}

// sessionPaused says whether the device playing a recorded session is
// paused right now.
func (s *Server) sessionPaused(sessionID int64) bool {
	for _, d := range s.deviceTrackers() {
		if o, sess := d.tr.Last(); sess != nil && sess.ID == sessionID {
			return o.State != model.StatePlaying // paused, or stopped until it closes
		}
	}
	return false
}

// sessionInAd says whether a recorded session's device is in an ad break.
func (s *Server) sessionInAd(sessionID int64) bool {
	for _, d := range s.deviceTrackers() {
		if o, sess := d.tr.Last(); sess != nil && sess.ID == sessionID {
			return o.State == model.StatePlaying && o.Ad
		}
	}
	return false
}

// sessionDuration is how long what plays is, as its player says it exactly
// (the databases list whole, nominal minutes).
func (s *Server) sessionDuration(sessionID int64) *time.Duration {
	for _, d := range s.deviceTrackers() {
		if o, sess := d.tr.Last(); sess != nil && sess.ID == sessionID {
			if d.kind == "browser" && o.Duration != nil && !o.Ad {
				x := *o.Duration
				return &x
			}
			if isPlexApp(o.App.ID) {
				return s.plexLength(sessionID)
			}
			if o.Duration == nil || o.Ad {
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if its, err := s.Store.Items(ctx, sessionID); err == nil && len(its) == 1 && its[0].PlayerMinutes(*o.Duration) > 0 {
				x := *o.Duration
				return &x
			}
			return nil
		}
	}
	return nil
}

func hostOnly(h string) string {
	if hh, _, err := net.SplitHostPort(h); err == nil {
		return hh
	}
	return h
}

func (s *Server) modelOf(host string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.models[host]
}

// learnModels asks the network what each TV is (its own answer:
// "Xiaomi MIBOX4"), so two TVs of the same brand can be
// told apart. A TV that is off does not answer, so what was learned is kept
// in models.json, and while a TV's model is still unknown it asks again every
// few minutes instead of every few hours.
func (s *Server) learnModels(ctx context.Context) {
	path := ""
	if s.DataDir != "" {
		path = filepath.Join(s.DataDir, "models.json")
	}
	s.mu.Lock()
	if s.models == nil {
		s.models = map[string]string{}
	}
	if b, err := os.ReadFile(path); path != "" && err == nil {
		_ = json.Unmarshal(b, &s.models)
	}
	s.mu.Unlock()
	for {
		if found, err := discover.Scan(ctx, 0); err == nil {
			s.mu.Lock()
			changed := false
			for _, f := range found {
				if m, _, _ := strings.Cut(strings.TrimSpace(f.Model), "."); m != "" && s.models[f.Host] != m {
					s.models[f.Host], changed = m, true
				}
			}
			var b []byte
			if changed && path != "" {
				b, _ = json.MarshalIndent(s.models, "", " ")
			}
			s.mu.Unlock()
			if b != nil {
				_ = os.WriteFile(path, b, 0o600)
			}
		}
		wait := 6 * time.Hour
		for _, d := range s.deviceTrackers() {
			if d.kind == "androidtv" && s.modelOf(d.host) == "" { // a browser or Jellyfin says its own
				wait = 10 * time.Minute
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// plexLength is the exact length of the file Plex plays for a box session
// (TMDB lists whole, nominal minutes: the bar ran ahead or behind).
func (s *Server) plexLength(sessionID int64) *time.Duration {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	its, err := s.Store.Items(ctx, sessionID)
	if err != nil || len(its) == 0 {
		return nil
	}
	it := its[len(its)-1]
	for _, n := range s.plexShowing(ctx) {
		if n.Duration > 0 && it.SameTitle(n.Identity) {
			d := n.Duration
			return &d
		}
	}
	return nil
}
