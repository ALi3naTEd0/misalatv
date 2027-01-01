// Package server wires MiSalaTV together: each configured TV or box feeds
// its own engine tracker, what a device publishes is identified when that
// is certain, and Plex's own history is imported every few minutes.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/deliver"
	"github.com/ALi3naTEd0/misalatv/internal/discover"
	"github.com/ALi3naTEd0/misalatv/internal/engine"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/presence"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/source"
	"github.com/ALi3naTEd0/misalatv/internal/source/androidtv"
	"github.com/ALi3naTEd0/misalatv/internal/source/browser"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/update"
)

// Server is a running MiSalaTV.
type Server struct {
	// LocalKey, when set, is what callers on this machine must send to be
	// the owner (the TV app's engine: other apps on the TV share 127.0.0.1)
	LocalKey string
	Config   *config.Config
	Store    *store.Store
	Log      *slog.Logger
	// Ident identifies titles; nil without a TMDB key (sessions are still
	// recorded, and identified later).
	Ident *identify.Identifier
	// PlexEvery is how often Plex's history is imported; 0 = 5 min.
	PlexEvery time.Duration
	// DataDir holds what MiSalaTV keeps next to its database (the saved
	// Netflix session).
	DataDir string
	// Version is shown by the dashboard.
	Version string

	mu        sync.Mutex
	cfgMu     sync.Mutex        // one change to the settings at a time (settings.go)
	models    map[string]string // a TV's model by its host, as the network says it
	versions  map[int64]string  // the app's version on a device, as it says it
	plex      *plex.Client      // set by Run when Plex is configured
	plexNow   plexNow
	plexAcct  plexAccount
	jf        jellyfinLink
	tubi      tubiPages       // what Tubi's site says of what plays in its app
	nfLooked  time.Time       // when the bookmarks were last read (several requests)
	splitDone map[string]bool // Netflix splits already made (session/entry)
	nfTried   map[int64]int   // closed Netflix sessions already looked up by bookmark
	nf        *netflix.Client // the Netflix connection, when Netflix is on
	nfRead    time.Time       // when the Netflix viewing activity was last read
	nfRun     sync.Mutex      // held while IdentifyNetflix runs
	trackers  []deviceTracker // one per TV or box, guarded by mu
	runCtx    context.Context
	wg        *sync.WaitGroup
	// ConfigPath is the settings file, rewritten when a device is added
	// from the dashboard; "" = devices added there last until a restart.
	ConfigPath string
	connect    connectState // Connect Netflix from the dashboard
	primeConn  connectState // Connect Prime Video from the dashboard
	pv         primeState   // the Prime Video session and what it last said
	signIns    signIns      // Trakt / Simkl sign-ins from the dashboard
	browserHub browser.Hub  // the browser extension's reports, to each browser's source
	browserMu  sync.Mutex   // the browsers' tokens
	discord    *presence.Runner
	local      *androidtv.Local            // this TV, when MiSalaTV runs on it (kind "local")
	tvFeeds    map[string]*androidtv.Local // what each TV's MiSalaTV app reports, by device name (guarded by mu)
	tvRel      *androidtv.AppRelease       // the TV app installed over ADB
	pusher     Pusher                      // sends notices to the phone app (push.go)
	tvMu       sync.Mutex                  // the TV apps' tokens
	tvOpen     tvOrders                    // titles phones sent to each TV
	remote     *remote                     // remote access: devices waiting to come in
	// Restart makes Run return so the command starts again with the saved
	// settings (the setup assistant); nil = changes wait for a restart.
	Restart func()
	// Packaged: the Microsoft Store's build, which the Store updates.
	Packaged bool
	// Reexec makes Run return so the command starts the program again, a
	// new version now in its place (update.go); nil = MiSalaTV does not
	// update itself.
	Reexec  func()
	updater *update.Updater
	mark    func(context.Context) (string, error) // guarded by mu
	// Listen overrides the settings' dashboard address (-listen), unsaved.
	Listen string

	// newSource builds a device's source; tests replace it.
	newSource func(d config.Device, id int64) source.Source
}

// New prepares a server from the settings: the TMDB key and Plex token are
// read from the environment or the settings' env files.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Server {
	s := &Server{Config: cfg, Store: st, Log: log}
	key := cfg.Secret("MISALATV_TMDB_KEY", "TMDB_API_KEY")
	if key == "" {
		key = identify.DefaultKey
	}
	if key != "" {
		s.Ident = &identify.Identifier{Catalog: &identify.TMDB{Key: key, Language: cfg.Language}, Aliases: st,
			Posters: &identify.IMDb{}, History: st, Region: cfg.Country()}
		// your own TheTVDB key, or MiSalaTV's through its cloud (the key
		// never ships in the app)
		relay := strings.TrimRight(cfg.CloudURL, "/")
		if relay == "" {
			relay = cloud.DefaultURL
		}
		tv := &identify.TVDB{Key: cfg.Secret("MISALATV_TVDB_KEY", "TVDB_API_KEY"), PIN: cfg.Secret("MISALATV_TVDB_PIN", "TVDB_PIN"), Relay: relay}
		log.Info("TheTVDB on: episode lengths TMDB lacks are asked there", "own_key", tv.Key != "")
		s.Ident.EpisodeRuntimes = append(s.Ident.EpisodeRuntimes, identify.Remembered(identify.RuntimeSource{Name: "TheTVDB", Own: true,
			Get: func(ctx context.Context, it model.Item) (identify.EpisodeFacts, error) {
				return tv.Episode(ctx, it.TVDB, it.Season, it.Episode)
			}}))
	} else {
		log.Warn("no TMDB key (MISALATV_TMDB_KEY): sessions are recorded but not identified")
	}
	return s
}

func (s *Server) source(d config.Device, id int64) source.Source {
	if s.newSource != nil {
		return s.newSource(d, id)
	}
	moved := func(host, hwid string) { s.deviceMoved(d.Kind, d.Name, host, hwid) }
	switch d.Kind {
	case "local":
		// the TV MiSalaTV runs on, as its app reports it (no ADB)
		l := androidtv.NewLocal(id)
		s.mu.Lock()
		s.local = l
		s.mu.Unlock()
		return l
	case "browser":
		return &browser.Source{Hub: &s.browserHub, DeviceID: id}
	case "jellyfin":
		return s.jellyfinSource(d, id)
	case "kodi":
		return s.kodiSource(d, id)
	case "emby":
		return s.embySource(d, id)
	case "player":
		return s.playersSource(id)
	case "tvapp", "phoneapp":
		// a TV with MiSalaTV's app and no ADB, or a phone: only what the
		// app reports
		return s.tvFeed(d.Name, id, true)
	default:
		var wait time.Duration
		if s.tvAppLinked(d.Name) {
			wait = tvAppGrace // let the app hand over what it kept first
		}
		return &androidtv.Source{Addr: d.Host, DeviceID: id, KeyPath: d.KeyFile, Log: s.Log.With("device", d.Name),
			Serial: d.ID, Moved: moved, App: s.tvFeed(d.Name, id, false), WaitForApp: wait,
			Release: s.tvRelease(), AppInstalled: func(host string, code func(context.Context, string) string) {
				if rm := s.remote; rm != nil {
					rm.expectTV(host, code)
				}
			},
			Find: func(ctx context.Context) []string {
				var out []string
				for _, h := range discover.ADBHosts(ctx) {
					if !s.otherDevice(d.Name, h) {
						out = append(out, h)
					}
				}
				return out
			}}
	}
}

// Run listens to every device and imports Plex until ctx ends.
func (s *Server) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	var plexClient *plex.Client
	s.mu.Lock()
	s.runCtx, s.wg = ctx, &wg
	devices := append([]config.Device(nil), s.Config.Devices...)
	s.mu.Unlock()
	go s.fillAccounts(ctx)
	for _, name := range s.Config.Dropped {
		s.Log.Warn("device left out: this version does not read its kind; its sessions stay in the history", "device", name)
	}
	if len(devices) > 0 {
		go s.learnModels(ctx)
	}
	s.startUpdater(ctx, &wg)
	// what the devices' loops read is ready before they start
	var sinks []sink.Sink
	if len(s.Config.Sinks) > 0 {
		var errs []error
		sinks, errs = deliver.Sinks(s.Config)
		for _, e := range errs {
			s.Log.Warn("destination not set up", "err", e)
		}
		for _, sk := range sinks {
			if tr, ok := sk.(*trakt.Trakt); ok && s.Ident != nil {
				s.Ident.EpisodeRuntimes = append(s.Ident.EpisodeRuntimes, identify.RuntimeSource{Name: "Trakt",
					Get: func(ctx context.Context, it model.Item) (identify.EpisodeFacts, error) {
						m, name, err := tr.Episode(ctx, it.TMDB, it.Season, it.Episode)
						return identify.EpisodeFacts{Runtime: m, Name: name}, err
					}})
			}
		}
	}
	if s.Config.Netflix && s.Ident != nil {
		path := netflix.SessionPath(s.DataDir)
		s.nf = &netflix.Client{Cookies: netflix.SessionCookies(path), SessionPath: path}
	}
	for _, d := range devices {
		if err := s.startDevice(ctx, &wg, d); err != nil {
			return err
		}
	}
	if s.Ident != nil {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.posterLoop(ctx)
		}()
		go func() {
			defer wg.Done()
			s.retryIdentifyLoop(ctx)
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.plexAccountLoop(ctx)
		}()
	}
	if len(s.Config.Sinks) > 0 {
		if len(sinks) > 0 {
			d := &deliver.Deliverer{Store: s.Store, Sinks: sinks, ReadOnly: s.Config.ReadOnly, Log: s.Log,
				MinRatio: s.Config.WatchedRatio()}
			// Live destinations follow playback as it happens; the send at the
			// end then only checks (and sends what the live stop missed).
			var live []sink.Live
			for _, sk := range sinks {
				if l, ok := sk.(sink.Live); ok && slices.Contains(s.Config.Live, sk.Name()) && !s.Config.ReadOnly {
					live = append(live, l)
				}
			}
			if len(live) > 0 {
				sc := &scrobbler{sinks: live, threshold: 100 * s.Config.WatchedRatio(), log: s.Log.With("part", "scrobble")}
				sc.watched = func(ctx context.Context, itemID int64, sinkName string) {
					if err := s.Store.MarkWatchedLive(ctx, itemID, sinkName, time.Now()); err != nil {
						s.Log.Warn("mark watched (live)", "err", err)
					}
				}
				sc.found = func(ctx context.Context, sinkName string, it model.Item, has bool, page string) {
					if page == "" {
						page = api.KnownPage(sinkName, it.Identity)
					}
					if err := s.Store.SetMatch(ctx, sinkName, it.Identity, has, page); err != nil {
						s.Log.Warn("title found (live)", "err", err)
					}
				}
				d.Live = sc.Following
				wg.Add(1)
				go func() {
					defer wg.Done()
					s.scrobbleLoop(ctx, sc)
				}()
				s.Log.Info("live scrobbling", "to", s.Config.Live)
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.deliverLoop(ctx, d)
			}()
		}
	}
	if s.nf != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.netflixLoop(ctx, s.nf)
		}()
	}
	if s.Ident != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.primeLoop(ctx)
		}()
	}
	if p := s.Config.Plex; p != nil {
		if token := s.Config.Secret("MISALATV_PLEX_TOKEN", "PLEX_TOKEN"); token == "" {
			s.Log.Warn("no Plex token (MISALATV_PLEX_TOKEN): Plex is not imported")
		} else {
			id, err := s.Store.EnsureDevice(ctx, store.LocalUserID, "plex", "Plex", p.URL)
			if err != nil {
				return err
			}
			db := p.DB
			if db == "" {
				db = plex.DefaultDBPath()
			}
			c := &plex.Client{URL: p.URL, Token: token, AccountID: p.Account, User: p.User, DeviceID: id, DBPath: db}
			plexClient = c
			s.mu.Lock()
			s.plex = c
			s.mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.importPlex(ctx, c, p.ImportDays)
			}()
		}
	}
	addr := s.Config.Listen
	if s.Listen != "" {
		addr = s.Listen
	}
	if addr != "off" {
		if addr == "" {
			addr = config.DefaultListen
		}
		if err := s.serveHTTP(ctx, &wg, addr); err != nil {
			s.Log.Error("dashboard not served", "addr", addr, "err", err)
		}
	}
	if mode := s.Config.Presence; mode == "on" || mode == "dry-run" {
		id := s.Config.DiscordClientID
		if id == "" {
			id = s.Config.Secret("MISALATV_DISCORD_CLIENT_ID")
		}
		if id == "" {
			id = presence.DefaultClientID
		}
		if id == "" && mode == "on" {
			s.Log.Warn("no Discord application id: the Discord status stays off")
		} else {
			r := &presence.Runner{ClientID: id, DryRun: mode == "dry-run", Log: s.Log}
			s.mu.Lock()
			s.discord = r
			s.mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.presenceLoop(ctx, r, plexClient)
			}()
		}
	}
	wg.Wait()
	// a request to Amazon under way (the dashboard's status may have sent
	// one) ends before MiSalaTV does: see prime.Client.fetch
	s.pv.mu.Lock()
	pc := s.pv.client
	s.pv.mu.Unlock()
	if pc != nil {
		pc.Wait()
	}
	return nil
}

// follow feeds one device's observations to its tracker. The source keeps
// running while the tracker works: observations wait in a buffer, and the
// oldest are dropped if the database stalls for minutes.
func (s *Server) follow(ctx context.Context, name string, src source.Source, tr *engine.Tracker) {
	obs := make(chan model.Observation, 256)
	go func() {
		defer close(obs)
		if err := src.Run(ctx, func(o model.Observation) {
			select {
			case obs <- o:
				return
			default:
			}
			// a burst (the TV app handing over what it kept while this
			// computer was off) waits for the tracker a while
			t := time.NewTimer(30 * time.Second)
			defer t.Stop()
			select {
			case obs <- o:
			case <-ctx.Done():
			case <-t.C:
				s.Log.Warn("observations dropped: the tracker is behind", "device", name)
			}
		}); err != nil {
			s.Log.Error("source stopped", "device", name, "err", err)
		}
	}()
	// session+title already sent to Auto, again every 10 minutes of
	// position: what was watched rules out titles shorter than that
	tried := map[string]bool{}
	var retryAt time.Time          // after a failed lookup (TMDB slow or down)
	var numbered model.Observation // the last title that came with its service's number
	host := ""
	if h, ok := src.(interface{ Addr() string }); ok {
		host = hostOf(h.Addr())
	}
	for o := range obs {
		switch src.Kind() {
		case "androidtv":
			o = s.fromApp(o)
			if o.ContentID != 0 {
				numbered = o
			} else if o.App.ID == numbered.App.ID && o.Hint.Title == numbered.Hint.Title {
				o.ContentID = numbered.ContentID
			}
			o = s.fromTubi(ctx, o)
		case "kodi", "jellyfin", "emby":
			o = s.toBox(o, host)
		}
		sess, err := tr.Observe(ctx, o)
		if err != nil {
			if ctx.Err() == nil {
				s.Log.Error("observe", "device", name, "err", err)
			}
			continue
		}
		if sess != nil && sess.Hint.Title != "" && s.Ident != nil {
			var mark time.Duration
			if sess.Position != nil {
				mark = *sess.Position / (10 * time.Minute)
			}
			key := fmt.Sprintf("%d\x00%s\x00%d\x00%t", sess.ID, sess.Hint.Key(), mark, s.onTubi(sess) != nil)
			if !tried[key] && time.Now().After(retryAt) {
				tried[key] = true
				if err := s.autoIdentify(ctx, sess); err != nil && ctx.Err() == nil {
					// a timeout is not an answer: ask again in half a minute
					delete(tried, key)
					retryAt = time.Now().Add(30 * time.Second)
				}
			}
		}
	}
}

// Mark is what MiSalaTV's icon beside the clock says (api.Mark); "" while
// it is not known.
func (s *Server) Mark(ctx context.Context) string {
	s.mu.Lock()
	mark := s.mark
	s.mu.Unlock()
	if mark == nil {
		return ""
	}
	m, err := mark(ctx)
	if err != nil {
		return ""
	}
	return m
}

// ReportLocal hands over the state of the TV MiSalaTV runs on, from its
// app; dropped while no "local" device runs.
func (s *Server) ReportLocal(snap androidtv.Snapshot) {
	s.mu.Lock()
	l := s.local
	s.mu.Unlock()
	if l != nil {
		l.Report(snap)
	}
}
