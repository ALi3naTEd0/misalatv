package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/deliver"
	"github.com/ALi3naTEd0/misalatv/internal/links"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/web"
)

// serveHTTP serves the dashboard and its API on addr until ctx ends.
func (s *Server) serveHTTP(ctx context.Context, wg *sync.WaitGroup, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	// HTTPS beside HTTP on the same port, for the apps (tlsdash.go)
	dir := s.DataDir
	if dir == "" {
		dir = "."
	}
	cert, certFP, err := dashCert(dir)
	if err != nil {
		ln.Close()
		return fmt.Errorf("dashboard certificate: %w", err)
	}
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	ln = bothListener{ln, tlsCfg}
	rm := newRemote(ctx, s.Store, addr)
	rm.localKey, rm.certFP = s.LocalKey, certFP
	rm.linkBrowser = s.LinkOtherBrowser
	rm.browserOf = s.browserOf
	rm.linkTV = s.LinkTVApp
	rm.linkPhone = s.LinkPhoneApp
	rm.tvReads = s.tvReads
	if rm.fixed && s.LocalKey == "" {
		if k := rm.newLogKey(); k != "" {
			s.Log.Info("open to your network: open misala.tv on your phone or laptop and type this key to let it in (it works once)", "key", k, "port", rm.port)
		}
	}
	s.mu.Lock()
	s.remote = rm
	s.mu.Unlock()
	a := &api.API{Store: s.Store, Ident: s.Ident, Version: s.Version, Sinks: s.Config.Sinks, ReadOnly: s.Config.ReadOnly,
		Presence: s.Config.Presence, Log: s.Log.With("part", "api")}
	if s.Ident != nil {
		a.Links = &links.Finder{Store: s.Store, Version: s.Version, HTTP: &http.Client{Timeout: 10 * time.Second}}
	}
	a.Devices = api.DeviceHooks{States: s.DeviceStates, Scan: s.Scan, Add: s.AddDevice, SetTest: s.SetDeviceTest, RemoveBrowser: s.RemoveBrowser, UnlinkApp: s.UnlinkApp,
		ConnectNetflix: s.ConnectNetflix, NetflixStatus: s.NetflixStatus,
		ConnectPrime: s.ConnectPrime, PrimeStatus: s.PrimeStatus, ConfirmPrime: s.ConfirmPrimeProfile,
		StartSignIn: s.StartSignIn, SignInStatus: s.SignInStatus, SignOut: s.SignOut}
	a.Setup = api.SetupHooks{Needed: s.SetupNeeded, State: s.SetupState, Apply: s.ApplySetup}
	if s.DataDir != "" {
		a.Backup = api.BackupHooks{Dir: s.DataDir, Restore: s.RestoreBackup}
	}
	a.LiveExtra = s.PlexSessions
	a.PlexLinked = func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.plex != nil
	}
	a.AutoIdentify = s.AutoIdentifySession
	a.ProfileRead = s.profileRead
	listSinks, _ := deliver.Sinks(s.Config)
	a.Lists = func() []sink.Lister {
		var out []sink.Lister
		for _, sk := range listSinks {
			if l, ok := sk.(sink.Lister); ok {
				out = append(out, l)
			}
		}
		s.mu.Lock()
		px := s.plex
		s.mu.Unlock()
		if px != nil {
			out = append(out, px)
		}
		return out
	}
	a.InPlex = s.inPlex
	if len(s.Config.Sinks) > 0 {
		sinks, _ := deliver.Sinks(s.Config) // their errors are logged where they send
		a.ForgetPlayback = func(items []model.Item) { go s.forgetPlayback(sinks, items) }
		for _, sk := range sinks {
			if tr, ok := sk.(*trakt.Trakt); ok {
				a.TraktPage = tr.Page
			}
		}
		a.Raters = func() []sink.Rater {
			var out []sink.Rater
			for _, sk := range sinks {
				if r, ok := sk.(sink.Rater); ok {
					out = append(out, r)
				}
			}
			return out
		}
		a.WatchedShows = func(ctx context.Context) ([]sink.WatchedShow, error) {
			var out []sink.WatchedShow
			var failed error
			for _, sk := range sinks {
				sr, ok := sk.(sink.ShowSeer)
				if !ok {
					continue
				}
				shows, err := sr.WatchedShows(ctx)
				if err != nil {
					s.Log.Warn("new episodes: what you watched", "destination", sk.Name(), "err", err)
					failed = err
					continue
				}
				out = append(out, shows...)
			}
			return out, failed
		}
		a.Seen = func(ctx context.Context) map[string]bool {
			out := map[string]bool{}
			for _, sk := range sinks {
				sr, ok := sk.(sink.Seer)
				if !ok {
					continue
				}
				seen, err := sr.Seen(ctx)
				if err != nil {
					s.Log.Warn("for you: what you watched", "destination", sk.Name(), "err", err)
					continue
				}
				for k := range seen {
					out[k] = true
				}
			}
			return out
		}
	}
	a.Paused = s.sessionPaused
	a.InAd = s.sessionInAd
	a.LiveDuration = s.sessionDuration
	a.UI = web.Build()
	a.TestMode = s.Config.TestMode
	if !s.Config.ReadOnly {
		a.Live = s.Config.Live
	}
	a.DiscordLive = func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.discord.Connected()
	}
	if nf := s.nf; nf != nil {
		a.NetflixProfile = func(ctx context.Context) (string, error) {
			p, err := nf.Profile(ctx)
			if err != nil {
				return "", err
			}
			return p.Name, nil
		}
	}
	a.RemoteWaiting = rm.Waiting
	if u := s.updater; u != nil {
		a.Update, a.UpdateNow, a.CheckUpdate = u.State, u.Now, u.Check
	}
	cl := s.cloudLink(ctx, wg)
	rm.browserRelay, rm.phoneRelay = cl.BrowserRelay, cl.PhoneRelay
	rm.forgetApp = func(ctx context.Context, device string) {
		if err := s.unlinkApp(ctx, device); err != nil {
			s.Log.Warn("could not unlink the phone app", "device", device, "err", err)
			return
		}
		s.Log.Info("phone app unlinked: removed from Remote access", "device", device)
	}
	rm.awaySite = func(ctx context.Context) string {
		if st := cl.State(ctx); st.State == "linked" {
			return st.Site
		}
		return ""
	}
	a.Cloud = func(ctx context.Context) *api.CloudLink {
		st := cl.State(ctx)
		return &api.CloudLink{State: st.State, Account: st.Account, Relay: st.Relay, Name: st.Name}
	}
	mux := http.NewServeMux()
	rm.routes(mux)
	s.browserRoutes(mux)
	s.tvAppRoutes(mux)
	s.phoneAppRoutes(mux)
	s.pushRoutes(mux)
	cloudRoutes(mux, cl)
	if s.DataDir != "" {
		s.copyRoutes(mux, s.cloudCopies(ctx, wg, cl), rm.port)
	}
	s.jellyfinRoutes(mux)
	s.kodiRoutes(mux)
	s.playersRoutes(mux)
	s.embyRoutes(mux)
	s.mu.Lock()
	s.mark = a.Mark
	s.mu.Unlock()
	mux.Handle("/api/", a.Handler())
	mux.Handle("/", web.Handler())
	cloudRelay(ctx, wg, cl, s.awayGate(mux))
	s.pushLoop(ctx, wg, cl, rm, a.Handler())
	hs := &http.Server{Handler: guard(rm.gate(mux), s.Config.AllowedHosts), ReadHeaderTimeout: 10 * time.Second,
		ConnContext: markOtherUser}
	s.Log.Info("dashboard", "url", "http://"+ln.Addr().String()+"/")
	dl := &dashListener{hs: hs, base: addr, wg: wg, tls: tlsCfg, log: func(msg string, args ...any) { s.Log.Info(msg, args...) }}
	dl.serve(ln)
	rm.rebind = dl.open
	if rm.on && !rm.fixed {
		if err := dl.open(true); err != nil {
			s.Log.Warn("remote access", "err", err)
		}
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-ctx.Done()
		sc, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		hs.Shutdown(sc)
	}()
	return nil
}
