// Package server wires MiSalaTV together: each configured TV or box feeds
// its own engine tracker, what a device publishes is identified when that
// is certain, and Plex's own history is imported every few minutes.
package server

import (
	"cmp"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/links"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/chromium"
	"github.com/ALi3naTEd0/misalatv/internal/cloud"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/deliver"
	"github.com/ALi3naTEd0/misalatv/internal/discover"
	"github.com/ALi3naTEd0/misalatv/internal/engine"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/presence"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/source"
	"github.com/ALi3naTEd0/misalatv/internal/source/androidtv"
	"github.com/ALi3naTEd0/misalatv/internal/source/browser"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/update"
	"github.com/ALi3naTEd0/misalatv/internal/web"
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
		s.Ident.EpisodeRuntimes = append(s.Ident.EpisodeRuntimes, identify.Remembered(identify.RuntimeSource{Name: "TheTVDB",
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
		sinks, errs := deliver.Sinks(s.Config)
		for _, e := range errs {
			s.Log.Warn("destination not set up", "err", e)
		}
		if len(sinks) > 0 {
			d := &deliver.Deliverer{Store: s.Store, Sinks: sinks, ReadOnly: s.Config.ReadOnly, Log: s.Log,
				MinRatio: s.Config.WatchedRatio()}
			for _, sk := range sinks {
				if tr, ok := sk.(*trakt.Trakt); ok && s.Ident != nil {
					s.Ident.EpisodeRuntimes = append(s.Ident.EpisodeRuntimes, identify.RuntimeSource{Name: "Trakt",
						Get: func(ctx context.Context, it model.Item) (identify.EpisodeFacts, error) {
							m, name, err := tr.Episode(ctx, it.TMDB, it.Season, it.Episode)
							return identify.EpisodeFacts{Runtime: m, Name: name}, err
						}})
				}
			}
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
	if s.Config.Netflix && s.Ident != nil {
		path := netflix.SessionPath(s.DataDir)
		s.nf = &netflix.Client{Cookies: netflix.SessionCookies(path), SessionPath: path}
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

type deviceTracker struct {
	id      int64
	host    string
	kind    string
	name    string
	keyFile string
	test    bool // in test mode: kept apart, never sent nor shown on Discord
	tr      *engine.Tracker
}

// notShownOnTV are apps the TV status skips: music.
var notShownOnTV = map[string]bool{"com.spotify.tv.android": true, "com.google.android.youtube.tvmusic": true}

// presenceLoop updates the Discord status every five seconds: the box
// first, then Plex on any device.
func (s *Server) presenceLoop(ctx context.Context, r *presence.Runner, px *plex.Client) {
	defer r.Close()
	for {
		// read each time: devices added from the dashboard join without a restart
		trackers := s.deviceTrackers()
		order := filterKind(trackers, playerKinds...)
		r.Show(s.nowPlaying(ctx, order, px), time.Now())
		select {
		case <-ctx.Done():
			r.Show(nil, time.Now())
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// playerKinds are the devices whose plays Discord shows and Live follows:
// the box read by ADB, the TV's and the phone's own apps, the TV MiSalaTV
// itself runs on, and browsers. Each new kind goes here: the phone and the
// TV app were left out when they came (2026-12-10), and "local" until 2026-12-23.
var playerKinds = []string{"androidtv", "tvapp", "local", "phoneapp", "browser", "player"}

// filterKind keeps the devices of one kind that are yours: a device in test
// mode is never shown on Discord nor followed live by Trakt or Simkl.
func filterKind(ts []deviceTracker, kinds ...string) []deviceTracker {
	var out []deviceTracker
	for _, t := range ts {
		if slices.Contains(kinds, t.kind) && !t.test {
			out = append(out, t)
		}
	}
	return out
}

// nowPlaying is what the Discord status shows, or nil: what plays on any
// device or on Plex before anything paused (a browser tab left paused
// does not hide the TV), and a pause only while its session is open.
func (s *Server) nowPlaying(ctx context.Context, order []deviceTracker, px *plex.Client) *presence.Now {
	var paused *presence.Now
	for _, d := range order {
		o, sess := d.tr.Last()
		if o.App.ID == "" || notShownOnTV[o.App.ID] || (o.State != model.StatePlaying && o.State != model.StatePaused) {
			continue
		}
		if isPlexApp(o.App.ID) && s.plexServerSees(ctx) {
			continue // the linked server tells it, with exact IDs
		}
		if o.State == model.StatePaused && (sess == nil || paused != nil) {
			continue // a pause whose session closed, or not the first one
		}
		n := &presence.Now{App: o.App, State: o.State, Hint: o.Hint, Position: o.Position}
		if sess != nil {
			n.Played = sess.Played
			if its, err := s.Store.Items(ctx, sess.ID); err == nil && len(its) > 0 {
				n.Item = &its[len(its)-1]
			}
		}
		if o.State == model.StatePlaying {
			return n
		}
		paused = n
	}
	if pn := s.plexPresence(ctx, px); pn != nil && (pn.State == model.StatePlaying || paused == nil) {
		return pn
	}
	return paused
}

// plexPresence is what your Plex server says plays, or nil.
func (s *Server) plexPresence(ctx context.Context, px *plex.Client) *presence.Now {
	if px == nil {
		return nil
	}
	now := s.plexShowing(ctx)
	if len(now) == 0 {
		return nil
	}
	p := now[0]
	it := &model.Item{Identity: p.Identity, RuntimeMinutes: int(p.Duration.Minutes())}
	if s.Ident != nil && (it.TMDB != 0 || it.IMDb != "") {
		it.Poster = s.Ident.Poster(ctx, *it)
	}
	off := p.Offset
	return &presence.Now{App: model.App{ID: "plex", Name: "Plex"}, State: p.State, Item: it, Position: &off, Device: p.Device}
}

// openMine is your newest open session in these apps (Netflix's): a test
// device's never matches your account's activity.
func (s *Server) openMine(ctx context.Context, apps []string, before time.Time) (*model.Session, error) {
	sess, err := s.Store.OpenIn(ctx, apps, before)
	if err != nil || sess == nil || sess.UserID != store.LocalUserID {
		return nil, err
	}
	return sess, nil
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

// appLength is how long the app says what plays in an open session is, 0
// when it does not say.
func (s *Server) appLength(sess *model.Session) time.Duration {
	for _, d := range s.deviceTrackers() {
		if o, cur := d.tr.Last(); cur != nil && cur.ID == sess.ID && o.Duration != nil && !o.Ad && o.Hint.Title == sess.Hint.Title {
			return *o.Duration
		}
	}
	return 0
}

// autoIdentify identifies a session from what its device published, when
// identify.Auto is sure. A session that already has items is left alone.
// The error is a failed lookup, worth trying again; "no sure match" is nil.
func (s *Server) autoIdentify(ctx context.Context, sess *model.Session) error {
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return nil
	}
	if it := s.jellyfinItem(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", sess.App.Name)
		return nil
	}
	if it := s.plexOnBox(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "plex server")
		return nil
	}
	if it := s.plexAccountMatch(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "plex account")
		return nil
	}
	if it, err := s.tubiFilm(ctx, sess); err != nil {
		return err
	} else if it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "by", "tubitv.com")
		return nil
	}
	about := *sess
	about.Length = s.appLength(sess)
	if t := s.onTubi(sess); t != nil && t.Show != "" {
		about.Hint.Title = t.Show + " " + t.Name // the app names only the episode
	}
	it, how, err := s.Ident.Auto(ctx, sess.UserID, &about)
	if err != nil {
		s.Log.Warn("identify", "session", sess.ID, "title", sess.Hint.Title, "err", err)
		return err
	}
	if it == nil {
		return nil
	}
	sinks := s.Config.Sinks
	it.Guessed = how.Guessed() // a guessed episode waits for you to confirm it before going anywhere
	if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, sinks, time.Now()); err != nil {
		s.Log.Error("identify", "session", sess.ID, "err", err)
		return err
	}
	s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", how, "app_length", about.Length)
	return nil
}

// retryIdentifyLoop tries automatic identification again on the last three
// days' unidentified sessions: half a minute after start (so a new rule
// reaches sessions recorded before it) and every 15 minutes, each session
// and title at most once an hour.
func (s *Server) retryIdentifyLoop(ctx context.Context) {
	tried := map[string]time.Time{}
	wait := 30 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 15 * time.Minute
		list, err := s.Store.UnidentifiedWithHint(ctx, store.LocalUserID, time.Now().Add(-72*time.Hour))
		if err != nil {
			s.Log.Warn("identify again", "err", err)
			continue
		}
		for _, sess := range list {
			key := fmt.Sprintf("%d\x00%s", sess.ID, sess.Hint.Key())
			if time.Since(tried[key]) < time.Hour {
				continue
			}
			tried[key] = time.Now()
			_ = s.autoIdentify(ctx, sess)
		}
	}
}

// importPlex brings in Plex's own history now and every PlexEvery.
func (s *Server) importPlex(ctx context.Context, c *plex.Client, days int) {
	every := s.PlexEvery
	if every <= 0 {
		every = 5 * time.Minute
	}
	for {
		if n, err := s.ImportPlex(ctx, c, days); err != nil {
			s.Log.Warn("Plex import", "err", err)
		} else if n > 0 {
			s.Log.Info("Plex import", "added", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// ImportPlex imports Plex plays since the last one it has (minus two days,
// for plays recorded late), or the last days on the first run.
func (s *Server) ImportPlex(ctx context.Context, c *plex.Client, days int) (int, error) {
	since := time.Now().AddDate(0, 0, -days)
	var last sql.NullInt64
	if err := s.Store.DB().QueryRowContext(ctx, "SELECT MAX(ended_at) FROM sessions WHERE device_id = ?",
		c.DeviceID).Scan(&last); err != nil {
		return 0, err
	}
	if last.Valid {
		if t := time.UnixMilli(last.Int64).Add(-48 * time.Hour); t.After(since) {
			since = t
		}
	}
	plays, err := c.Plays(ctx, since)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, p := range plays {
		// watched on the box: that session is the viewing, the play adds its IDs
		joined := false
		for _, app := range plexApps {
			j, err := s.Store.AttachPlay(ctx, p, app, s.Config.Sinks, time.Now())
			if err != nil {
				return added, err
			}
			if joined = j; joined {
				break
			}
		}
		if joined {
			continue
		}
		ok, err := s.Store.AddPlay(ctx, p, "plex", "Plex", s.Config.Sinks, time.Now())
		if err != nil {
			return added, err
		}
		if ok {
			added++
		}
	}
	return added, nil
}

// posterLoop fills missing posters every two minutes; a title without any
// is retried every six hours.
func (s *Server) posterLoop(ctx context.Context) {
	tried := map[int64]time.Time{}
	for {
		if n, err := s.FillPosters(ctx, tried); err != nil {
			s.Log.Warn("posters", "err", err)
		} else if n > 0 {
			s.Log.Info("posters filled", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
	}
}

// netflixWaiting: a Netflix session began a short while ago and is not
// identified yet. One that stays unknown (another profile's) is left to the
// usual rounds.
func (s *Server) netflixWaiting(ctx context.Context) bool {
	open, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || open == nil || time.Since(open.StartedAt) > netflixQuickFor {
		return false
	}
	its, err := s.Store.Items(ctx, open.ID)
	return err == nil && len(its) == 0
}

// FillPosters gives a poster to recent items without one: TMDB again, then
// IMDb (see identify.Identifier.Poster). tried remembers attempts.
func (s *Server) FillPosters(ctx context.Context, tried map[int64]time.Time) (int, error) {
	items, err := s.Store.ItemsWithoutPoster(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if time.Since(tried[it.ID]) < 6*time.Hour {
			continue
		}
		tried[it.ID] = time.Now()
		if p := s.Ident.Poster(ctx, it); p != "" {
			if err := s.Store.SetPoster(ctx, it.ID, p); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// netflixEvery is how often Netflix is asked, and netflixQuickFor how long
// after a session starts it is asked more often, until its title is known.
const (
	netflixEvery    = 2 * time.Minute
	netflixQuickFor = 20 * time.Minute
)

// netflixLoop identifies Netflix sessions from the account's viewing
// activity every two minutes, asking Netflix only while some from the last
// week wait (one request; titles' metadata is cached).
func (s *Server) netflixLoop(ctx context.Context, c *netflix.Client) {
	for {
		if n, err := s.IdentifyNetflix(ctx, c); err != nil {
			s.Log.Warn("Netflix", "err", err)
		} else if n > 0 {
			s.Log.Info("Netflix sessions identified", "count", n)
		}
		// Netflix writes a title into your activity a few minutes after it
		// starts: while one plays unidentified, ask every 30 s.
		every := netflixEvery
		if s.netflixWaiting(ctx) {
			every = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// IdentifyNetflix matches unidentified Netflix sessions of the last week
// with the viewing activity and identifies the ones it is sure about.
func (s *Server) IdentifyNetflix(ctx context.Context, c *netflix.Client) (int, error) {
	s.nfRun.Lock() // the loop and the Auto button never read at once
	defer s.nfRun.Unlock()
	pending, err := s.Store.Unidentified(ctx, netflix.Apps, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return 0, err
	}
	open, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || (len(pending) == 0 && open == nil) {
		return 0, err
	}
	viewed, err := c.Activity(ctx, 0, 50)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.nfRead = time.Now()
	s.mu.Unlock()
	n := s.correctNetflix(ctx, c, viewed) + s.splitNetflix(ctx, c, viewed)
	used := map[int64]bool{}
	identify := func(pairs []netflix.Pair, by string) error {
		for _, p := range pairs {
			used[p.Session.ID] = true
			it, err := netflix.Resolve(ctx, c, s.Ident, p.Viewed)
			if err != nil {
				s.Log.Warn("Netflix", "title", p.Viewed.Title, "err", err)
				continue
			}
			if it == nil {
				s.Log.Info("Netflix title not identified for sure", "session", p.Session.ID, "title", p.Viewed.Title, "series", p.Viewed.SeriesTitle, "by", by)
				continue
			}
			if err := s.Store.Identify(ctx, p.Session.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
				return err
			}
			s.Log.Info("identified", "session", p.Session.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", by)
			n++
		}
		return nil
	}
	// Own entries first, then the bookmark (Netflix's own record of what
	// played when and where), then titles picked up mid-way by where they stopped
	// (whatever was watched in between), and only then sessions taken as the
	// newest entry: that guess is right for a title restarted from the top,
	// wrong for one picked up again after another title.
	if err := identify(netflix.Match(pending, viewed), "netflix"); err != nil {
		return n, err
	}
	// Bookmarks take a request per title: not at every quick look.
	if time.Since(s.nfLooked) < netflixEvery-time.Second {
		return n, nil
	}
	s.nfLooked = time.Now()
	if err := identify(s.netflixBookmarks(ctx, c, pending, used, viewed), "netflix (bookmark)"); err != nil {
		return n, err
	}
	m, err := s.netflixResumes(ctx, c, pending, used, viewed)
	n += m
	if err != nil {
		return n, err
	}
	var rest []*model.Session
	for _, sess := range pending {
		if !used[sess.ID] && !netflix.MidTitle(sess) {
			rest = append(rest, sess)
		}
	}
	again := s.netflixPlayed(ctx, c, netflix.Continuations(rest, viewed, nil, time.Now()))
	err = identify(again, "netflix (played again)")
	return n, err
}

// netflixPlayed keeps the pairs whose title this profile played during the
// session, by its bookmark. A session with no entry of its own is the newest
// title started again, unless that title's bookmark stood still: then it is
// another one, which Netflix has not listed yet or plays on another profile
// (2026-12-31: a new title was taken for the one before it).
func (s *Server) netflixPlayed(ctx context.Context, c *netflix.Client, pairs []netflix.Pair) []netflix.Pair {
	var out []netflix.Pair
	for _, p := range pairs {
		id := p.Viewed.Series
		if id == 0 {
			id = p.Viewed.MovieID
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", p.Viewed.Title, "err", err)
			continue // asked again next round
		}
		// One title right after another: the first one's bookmark is from
		// seconds before, so with minutes played it must be from after that.
		since := p.Session.StartedAt
		if p.Session.LastPlayAt.Sub(since) >= 4*time.Minute {
			since = since.Add(3 * time.Minute)
		}
		if netflix.Untouched(md, p.Viewed.MovieID, since) {
			s.Log.Debug("Netflix: another title plays, not listed yet", "session", p.Session.ID, "not", p.Viewed.Title)
			continue
		}
		out = append(out, p)
	}
	return out
}

// bookmarkTitles is how many of the latest titles in the activity are read
// again for their bookmarks, and bookmarkTries how often a closed session is
// looked up that way (an open one is looked up every round until known).
const (
	bookmarkTitles = 8
	bookmarkTries  = 2
)

// netflixBookmarks pairs sessions with the movie or episode whose bookmark
// Netflix moved while they played, at the TV's position: what a session is
// even with no entry of its own (picked up again weeks later, started on
// another TV or at someone else's house, back to A after B), down to the
// episode. One request per title, only while a session waits.
func (s *Server) netflixBookmarks(ctx context.Context, c *netflix.Client, pending []*model.Session, used map[int64]bool, viewed []netflix.Viewed) []netflix.Pair {
	now := time.Now()
	var want []*model.Session
	for _, sess := range pending {
		if used[sess.ID] || (sess.Position == nil && sess.LivePosition == nil) || now.Sub(sess.StartedAt) < time.Minute {
			continue
		}
		if !sess.Open {
			if s.nfTried == nil {
				s.nfTried = map[int64]int{}
			}
			if s.nfTried[sess.ID] >= bookmarkTries {
				continue
			}
			s.nfTried[sess.ID]++
		}
		want = append(want, sess)
	}
	if len(want) == 0 {
		return nil
	}
	var out []netflix.Pair
	seen := map[int64]bool{}
	for _, v := range viewed {
		id := v.Series
		if id == 0 {
			id = v.MovieID
		}
		if seen[id] {
			continue
		}
		if seen[id] = true; len(seen) > bookmarkTitles {
			break
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", v.Title, "err", err)
			continue
		}
		left := want[:0]
		for _, sess := range want {
			if at, ok := netflix.AtBookmark(md, sess, now); ok {
				out = append(out, netflix.Pair{Session: sess, Viewed: at})
			} else {
				left = append(left, sess)
			}
		}
		if want = left; len(want) == 0 {
			break
		}
	}
	return out
}

// netflixResumes identifies Netflix sessions by where they start and stop
// (see identifyByPosition). Picking up mid-way also needs Netflix to show no
// newer entry, the hint that no new title began, and the title's bookmark to
// have moved since: a TV also plays other profiles, whose titles stop at the
// same minutes as yours and are not in your activity.
func (s *Server) netflixResumes(ctx context.Context, c *netflix.Client, pending []*model.Session, used map[int64]bool, viewed []netflix.Viewed) (int, error) {
	now := time.Now()
	return s.identifyByPosition(ctx, netflix.Apps, pending, used, "netflix (resumed)", func(sess *model.Session) bool {
		_, ok := netflix.ResumeStart(sess, viewed, now)
		return ok
	}, func(sess, earlier *model.Session) bool {
		at := netflix.Match([]*model.Session{earlier}, viewed)
		if c == nil || len(at) != 1 {
			return true // too old for the activity read: nothing to ask
		}
		id := at[0].Viewed.Series
		if id == 0 {
			id = at[0].Viewed.MovieID
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", at[0].Viewed.Title, "err", err)
			return false // asked again next round
		}
		if netflix.Untouched(md, at[0].Viewed.MovieID, sess.StartedAt) {
			s.Log.Debug("Netflix: not played on this profile", "session", sess.ID, "title", at[0].Viewed.Title)
			return false
		}
		return true
	})
}

// primeState is the one Prime Video client MiSalaTV uses (its cookie
// jar carries Amazon's renewals between requests) and what Amazon last
// said, so the dashboard does not ask Amazon every time it looks.
type primeState struct {
	mu           sync.Mutex
	client       *prime.Client
	connected    time.Time // the saved session's ConnectedAt the client was made for
	checked      time.Time
	active       string
	profiles     []string
	err          error
	waitUntil    time.Time     // Amazon refused: no requests before this
	refusals     int           // in a row: the wait grows 10, 20, 30 min
	fieldsLogged int           // how many history field names were last logged
	confirmed    bool          // the profile read is the TV's (you said so, or the only one)
	kick         chan struct{} // wakes primeLoop (a connect, the Auto button)
	retried      bool          // took the session again from the browser after this sign-out
	reopenedFor  int64         // the newest viewing the window was opened for by itself
	reopenAfter  time.Time     // not by itself before this: one opened not long ago, or Amazon asked to sign in
	asked        bool          // you asked (the Auto button, a connect): read even what looks settled
	nextLoop     time.Time     // when primeLoop looks again, for the dashboard
}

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

// profileRead is the profile history an app's sessions are matched against
// and when it was last read. Prime counts only once its profile is known to
// be the TV's: read from the wrong one, nothing would match, and the Prime
// setup says so instead.
func (s *Server) profileRead(appID string) (string, time.Time) {
	switch {
	case slices.Contains(netflix.Apps, appID):
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.nf == nil || s.nfRead.IsZero() {
			return "", time.Time{}
		}
		return "Netflix", s.nfRead
	case slices.Contains(prime.Apps, appID):
		s.pv.mu.Lock()
		c, ok := s.pv.client, s.pv.confirmed
		s.pv.mu.Unlock()
		if c == nil || !ok {
			return "", time.Time{}
		}
		if _, _, at, read := c.Last(); read {
			return "Prime Video", at
		}
	}
	return "", time.Time{}
}

// primeClient is the client for the saved session, made again when you
// connect again; nil when Prime Video is not connected.
func (s *Server) primeClient() *prime.Client {
	path := prime.SessionPath(s.DataDir)
	saved, err := prime.LoadSaved(path)
	if err != nil {
		return nil
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	s.pv.confirmed = saved.Confirmed
	if s.pv.client == nil || !saved.ConnectedAt.Equal(s.pv.connected) {
		s.pv.client = &prime.Client{Cookies: prime.SessionCookies(path), SessionPath: path, Log: s.Log.With("part", "prime").Info}
		// The wait after a refusal outlives a restart (connecting again saves
		// a session without one).
		s.pv.connected, s.pv.err, s.pv.checked, s.pv.retried = saved.ConnectedAt, nil, time.Time{}, false
		s.pv.reopenAfter = saved.ReopenAfter
		s.pv.waitUntil, s.pv.refusals = saved.WaitUntil, saved.Refusals
		if saved.SignedOutAt.After(saved.ConnectedAt) {
			s.pv.err = prime.ErrSignedOut // a restart does not ask with it again
		} else if time.Now().Before(saved.WaitUntil) {
			s.pv.err = prime.ErrRefused // still waiting: the dashboard says so
		}
	}
	return s.pv.client
}

// primeAllowed says whether asking Amazon now is wise: not after it signed
// the session out (until you connect again), nor while it refuses.
func (s *Server) primeAllowed() bool {
	// Not while the Prime window is open: it uses the same session and
	// renews its tokens; MiSalaTV takes them over when it closes.
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	if connecting {
		return false
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return !errors.Is(s.pv.err, prime.ErrSignedOut) && time.Now().After(s.pv.waitUntil)
}

// primeRefused says whether Amazon asked to wait (the session still works).
func (s *Server) primeRefused() bool {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return errors.Is(s.pv.err, prime.ErrRefused)
}

// primeSignedOut says whether Amazon signed the session out and MiSalaTV
// has not tried taking it again from its browser yet.
func (s *Server) primeSignedOut() bool {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return errors.Is(s.pv.err, prime.ErrSignedOut) && !s.pv.retried
}

// reconnectPrime takes the session again from MiSalaTV's browser profile,
// with no window: what connecting again does when the profile is still
// signed in, so you do not have to. Tried once per sign-out; when it fails,
// the dashboard asks you to connect as before.
func (s *Server) reconnectPrime(ctx context.Context) {
	s.pv.mu.Lock()
	s.pv.retried = true
	s.pv.mu.Unlock()
	c := &s.primeConn
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running = true
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.running = false; c.mu.Unlock() }()
	rctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := prime.Reconnect(rctx, filepath.Join(s.DataDir, "prime-browser"), prime.SessionPath(s.DataDir), s.Log.With("part", "prime").Info); err != nil {
		s.Log.Info("Prime Video: no newer sign-in in the browser; a window gets the session back when a viewing needs its title", "err", err)
		return
	}
	s.Log.Info("Prime Video: session taken again from the browser", "amazon_sites", prime.SavedSites(prime.SessionPath(s.DataDir)))
	s.primeKick()
}

// primeOut says whether Amazon ended the session (and no window is open).
func (s *Server) primeOut() bool {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return !connecting && errors.Is(s.pv.err, prime.ErrSignedOut)
}

// primeAskedToSign is how long MiSalaTV leaves the window alone after Amazon
// asked to sign in there and nobody did (Connect is always at hand).
const primeAskedToSign = 24 * time.Hour

// primeReopenGap is the least time between two windows MiSalaTV opens by
// itself. The limit is ours, not Amazon's: it may end a session minutes after
// giving it back, and windows one after another are a nuisance. A title that
// waits gets its window when the hour is up, or when you press Connect.
const primeReopenGap = time.Hour

// primeNoWindow is how soon to try again when the window could not open.
const primeNoWindow = 5 * time.Minute

// primeRest leaves the window alone for d, after a restart too.
func (s *Server) primeRest(d time.Duration) {
	until := time.Now().Add(d)
	prime.SetReopenAfter(prime.SessionPath(s.DataDir), until)
	s.primeClient() // a session just taken starts its state over: before setting it
	s.pv.mu.Lock()
	s.pv.reopenAfter = until
	s.pv.mu.Unlock()
}

// primeReopen says whether to get the session back now, by itself: Amazon
// ended it and a viewing waits for its title. Once per viewing, never sooner
// than primeReopenGap after the last window, and only once it has played a
// minute (Prime lists it by then). One whose name the history already gave
// needs no window.
func (s *Server) primeReopen(ctx context.Context, now time.Time) bool {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	s.pv.mu.Lock()
	out, last, after := errors.Is(s.pv.err, prime.ErrSignedOut), s.pv.reopenedFor, s.pv.reopenAfter
	s.pv.mu.Unlock()
	if connecting || !out || now.Before(after) {
		return false
	}
	pending, err := s.Store.Unidentified(ctx, prime.Apps, now.AddDate(0, 0, -7))
	if err != nil {
		return false
	}
	var newest int64
	for _, p := range pending {
		if p.LastPlayAt.Sub(p.StartedAt) >= time.Minute && !primeNamed(p) {
			newest = max(newest, p.ID)
		}
	}
	if newest <= last {
		return false
	}
	s.pv.mu.Lock()
	s.pv.reopenedFor = newest
	s.pv.mu.Unlock()
	return true
}

// reopenPrime is Connect without you: a window on this computer that closes
// by itself (prime.Reopen).
func (s *Server) reopenPrime(ctx context.Context) {
	c := &s.primeConn
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running, c.message, c.err, c.picking = true, "Getting your Prime Video session back: a window opens on the computer with misala.tv and closes by itself", "", false
	c.mu.Unlock()
	rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	err := prime.Reopen(rctx, filepath.Join(s.DataDir, "prime-browser"), prime.SessionPath(s.DataDir), s.Log.With("part", "prime").Info)
	c.mu.Lock()
	c.running, c.message = false, ""
	c.mu.Unlock()
	if errors.Is(err, chromium.ErrNoWindow) { // Amazon asked nothing: try again soon
		s.primeRest(primeNoWindow)
		s.pv.mu.Lock()
		s.pv.reopenedFor = 0
		s.pv.mu.Unlock()
		s.Log.Info("Prime Video: the window to get the session back could not open", "err", err, "again_in", primeNoWindow)
		return
	}
	if err != nil {
		s.primeRest(primeAskedToSign)
		s.Log.Info("Prime Video: the session did not come back by itself; connect again", "err", err)
		return
	}
	s.primeRest(primeReopenGap)
	s.Log.Info("Prime Video: the session came back by itself", "amazon_sites", prime.SavedSites(prime.SessionPath(s.DataDir)))
}

// primeBlocked says why primeAllowed is false.
func (s *Server) primeBlocked() string {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	if connecting {
		return "the Prime window is open"
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	if errors.Is(s.pv.err, prime.ErrSignedOut) {
		return "Amazon signed the session out"
	}
	return "Amazon refused; waiting until " + s.pv.waitUntil.Format(time.TimeOnly)
}

// primeNote keeps what a request to Amazon said.
func (s *Server) primeNote(err error) {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	s.pv.err = err
	switch {
	case errors.Is(err, prime.ErrSignedOut):
		prime.SetSignedOut(prime.SessionPath(s.DataDir), time.Now())
	case errors.Is(err, prime.ErrRefused):
		s.pv.refusals++
		wait := time.Duration(min(s.pv.refusals, 3)) * 10 * time.Minute
		s.pv.waitUntil = time.Now().Add(wait)
		prime.SetWait(prime.SessionPath(s.DataDir), s.pv.waitUntil, s.pv.refusals)
		s.Log.Info("Prime Video: Amazon refused, waiting", "minutes", wait.Minutes())
	case err == nil:
		if s.pv.refusals > 0 {
			prime.SetWait(prime.SessionPath(s.DataDir), time.Time{}, 0)
		}
		s.pv.refusals, s.pv.checked = 0, time.Now()
	}
}

// primeLoop identifies Prime Video sessions from the account's watch
// history every two minutes, asking Amazon only while Prime Video is
// connected, some session from the last week waits and Amazon has not
// refused or signed the session out.
func (s *Server) primeLoop(ctx context.Context) {
	idle := "" // why Prime Video was not read, logged when it changes
	kick := s.primeKicks()
	for {
		why := ""
		c := s.primeClient()
		switch {
		case c == nil:
			why = "not connected"
		case !s.primeAllowed():
			why = s.primeBlocked()
		}
		if why != idle {
			if why != "" {
				s.Log.Info("Prime Video not read", "why", why)
			}
			idle = why
		}
		if c != nil && s.primeSignedOut() {
			s.reconnectPrime(ctx) // once per sign-out, without a window
		}
		if c != nil && s.primeReopen(ctx, time.Now()) {
			s.reopenPrime(ctx)
			continue // reads at once if it is back
		}
		if why == "" {
			n, asked, err := s.IdentifyPrime(ctx, c)
			if err != nil {
				s.Log.Warn("Prime Video", "err", err)
			} else if n > 0 {
				s.Log.Info("Prime Video sessions identified", "count", n)
			}
			if asked && (err == nil || errors.Is(err, prime.ErrSignedOut) || errors.Is(err, prime.ErrRefused)) {
				s.primeNote(err)
			}
		}
		wait := 2 * time.Minute
		if s.primeOut() {
			wait = 20 * time.Second // the window waits only for the viewing's first minute; no request
		}
		s.pv.mu.Lock()
		if d := time.Until(s.pv.waitUntil); d > 0 && d < wait {
			wait = d + time.Second // as soon as the wait Amazon asked for is over
		}
		s.pv.nextLoop = time.Now().Add(wait)
		s.pv.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-kick:
			// asked now (a connect, the Auto button): still never sooner
			// than MinGap after the last read
			if c := s.primeClient(); c != nil {
				if d := time.Until(c.NextRead()); d > 0 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(d + time.Second):
					}
				}
			}
		}
	}
}

// IdentifyPrime matches unidentified Prime Video sessions of the last week
// with the watch history of the account's profiles and identifies the
// ones it is sure about.
func (s *Server) IdentifyPrime(ctx context.Context, c *prime.Client) (n int, asked bool, err error) {
	pending, err := s.Store.Unidentified(ctx, prime.Apps, time.Now().AddDate(0, 0, -7))
	if err != nil || len(pending) == 0 {
		return 0, false, err
	}
	// Where sessions start and stop needs no request, so it works while
	// Amazon refuses. It also finds a session whose history entry moved on:
	// Prime keeps one entry per title at the time it was last watched, so
	// picking the title up again before the first session was matched takes
	// its entry away.
	used := map[int64]bool{}
	if n, err = s.identifyByPosition(ctx, prime.Apps, pending, used, "prime (resumed)", func(sess *model.Session) bool {
		return time.Since(sess.StartedAt) >= netflix.ContinueAfter
	}, nil); err != nil {
		return n, false, err
	}
	var left []*model.Session
	for _, p := range pending {
		if !used[p.ID] {
			left = append(left, p)
		}
	}
	if pending = left; len(pending) == 0 {
		return n, false, nil
	}
	viewed, ok := c.ConnectRead()
	if !ok {
		s.pv.mu.Lock()
		you := s.pv.asked
		s.pv.mu.Unlock()
		if _, _, at, read := c.Last(); read && !you && !slices.ContainsFunc(pending, func(p *model.Session) bool { return !primeSettled(p, at) }) {
			return n, false, nil // asking again would say the same
		}
		viewed, err = c.HistoryPaced(ctx)
	}
	if errors.Is(err, prime.ErrTooSoon) {
		s.Log.Debug("Prime Video read moments ago")
		return n, false, nil
	}
	s.pv.mu.Lock()
	s.pv.asked = false
	s.pv.mu.Unlock()
	s.Log.Info("Prime Video history read", "entries", len(viewed), "waiting", len(pending), "err", err)
	if f := prime.Fields(); len(f) > 0 {
		s.pv.mu.Lock()
		changed := len(f) != s.pv.fieldsLogged
		s.pv.fieldsLogged = len(f) // once, and again only if Amazon adds some
		s.pv.mu.Unlock()
		if changed {
			s.Log.Info("Prime Video history fields", "names", strings.Join(f, " "))
		}
	}
	if err != nil {
		return n, true, err
	}
	pairs := prime.Match(pending, viewed, time.Now())
	if len(pairs) < len(pending) {
		// some session found nothing: say what the history's newest entries
		// are, so "not identified" can be told apart from "not listed yet"
		newest := append([]prime.Viewed(nil), viewed...)
		sort.Slice(newest, func(i, j int) bool { return newest[i].Time.After(newest[j].Time) })
		for i, v := range newest {
			if i == 3 {
				break
			}
			s.Log.Info("Prime Video history", "title", v.Title, "episode", v.EpisodeTitle, "kind", v.Kind, "watched", v.Time.Format(time.DateTime), "profile", v.Profile)
		}
	}
	for _, p := range pairs {
		var items []model.Item
		for _, v := range p.Viewed {
			it, err := prime.Resolve(ctx, s.Ident, v)
			if err != nil {
				s.Log.Warn("Prime Video", "title", v.Title, "episode", v.EpisodeTitle, "err", err)
			}
			if err == nil && it == nil {
				s.Log.Info("Prime Video title not identified for sure", "session", p.Session.ID, "title", v.Title, "episode", v.EpisodeTitle, "kind", v.Kind)
				s.primeHint(ctx, p.Session, v)
			}
			if err != nil || it == nil {
				items = nil // all or nothing: a gap would send a wrong list
				break
			}
			items = append(items, *it)
		}
		if len(items) == 0 {
			continue
		}
		if err := s.Store.Identify(ctx, p.Session.ID, items, s.Config.Sinks, time.Now()); err != nil {
			return n, true, err
		}
		for _, it := range items {
			s.Log.Info("identified", "session", p.Session.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "prime", "profile", p.Viewed[0].Profile)
		}
		n++
	}
	return n, true, nil
}

// primeHint keeps on the viewing the name Prime's history gave when no
// catalog has it for sure: the dashboard shows it, Identify starts from it,
// and the catalogs are asked again by that name (retryIdentifyLoop). The
// season and number stay out: they did not agree with the episode's name.
// In a browser the page already said the name.
func (s *Server) primeHint(ctx context.Context, sess *model.Session, v prime.Viewed) {
	if strings.HasPrefix(sess.App.ID, "web.") && sess.Hint.Title != "" {
		return
	}
	h := model.Hint{Title: v.Title}
	if v.Kind == "episode" && v.EpisodeTitle != "" {
		h = model.Hint{Title: v.EpisodeTitle, Subtitle: v.Title}
	}
	if h.Title == sess.Hint.Title && h.Subtitle == sess.Hint.Subtitle {
		return
	}
	if err := s.Store.SetName(ctx, sess.ID, h.Title, h.Subtitle); err != nil {
		s.Log.Warn("Prime Video", "session", sess.ID, "err", err)
	}
}

// primeNamed says whether Prime's history already gave a viewing's name (a
// browser's page gives its own).
func primeNamed(p *model.Session) bool {
	return p.Hint.Title != "" && !strings.HasPrefix(p.App.ID, "web.")
}

// primeSettled says whether reading the history again would tell nothing
// new about a viewing, last read at read. Asking every two minutes for one
// that no catalog has is what Amazon answers with 503 (2026-12-24).
// Each read also risks the session: one was ended ten minutes after a good
// read (2026-12-24). So a named viewing is read once more only when it ends,
// for what else played in it (Try again reads at once).
func primeSettled(p *model.Session, read time.Time) bool {
	named := primeNamed(p)
	if p.EndedAt == nil {
		return named
	}
	end := p.LastPlayAt
	if end.IsZero() {
		end = *p.EndedAt
	}
	if named {
		return read.After(end.Add(prime.Window))
	}
	return read.After(end.Add(30 * time.Minute)) // not in this profile's history
}

// fillRuntimes gives the week's episodes with no known length or name the
// ones EpisodeRuntimes have (TheTVDB, Trakt), each asked at most every 6
// hours: the progress bar, the title and the send need them.
func (s *Server) fillRuntimes(ctx context.Context, asked map[int64]time.Time) {
	s.playerRuntimes(ctx)
	s.fillFilmRuntimes(ctx, asked)
	if s.Ident == nil || len(s.Ident.EpisodeRuntimes) == 0 {
		return
	}
	items, err := s.Store.EpisodesMissingFacts(ctx, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return
	}
	for _, it := range items {
		if time.Since(asked[it.ID]) < 6*time.Hour {
			continue
		}
		asked[it.ID] = time.Now()
		f, from := s.Ident.FillRuntime(ctx, it)
		if m := f.Runtime; m > 0 && !f.Default && (it.RuntimeMinutes == 0 || it.RuntimeEstimated) {
			if err := s.Store.SetRuntime(ctx, it.ID, m); err == nil {
				s.Log.Info("episode length", "from", from, "item", it.ID, "tmdb", it.TMDB, "season", it.Season, "episode", it.Episode, "minutes", m)
			}
		}
		if name := model.EpisodeName(f.Name); name != "" && it.EpisodeTitle == "" {
			if err := s.Store.SetEpisodeTitle(ctx, it.ID, name); err == nil {
				s.Log.Info("episode name", "item", it.ID, "season", it.Season, "episode", it.Episode, "name", name)
			}
		}
	}
}

// netflixRetry is how soon a film's length is asked of Netflix again when
// it gave none.
const netflixRetry = 15 * time.Minute

// fillFilmRuntimes gives the week's films with no length the one TMDB has
// since (a film out today gets it within days), or else, for a film played
// in Netflix, Netflix's own (its link on TMDB names it): the progress bar
// and the send need it. Each film is asked at most every 6 hours.
func (s *Server) fillFilmRuntimes(ctx context.Context, asked map[int64]time.Time) {
	if s.Ident == nil || s.Ident.Catalog == nil {
		return
	}
	films, err := s.Store.FilmsMissingRuntime(ctx, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return
	}
	for _, f := range films {
		if time.Since(asked[f.Item.ID]) < 6*time.Hour {
			continue
		}
		asked[f.Item.ID] = time.Now()
		t, err := s.Ident.Catalog.Get(ctx, identify.Movie, f.Item.TMDB)
		if err != nil {
			continue
		}
		m, from := t.Runtime, "TMDB"
		s.mu.Lock()
		nf := s.nf
		s.mu.Unlock()
		if id := netflix.TitleID(t.Homepage); m == 0 && id > 0 && nf != nil && slices.Contains(netflix.Apps, f.AppID) {
			v, err := nf.Metadata(ctx, id)
			switch {
			case err != nil:
				s.Log.Info("film length: Netflix gave none", "item", f.Item.ID, "netflix", id, "err", err)
			case v.Type != "movie" || v.Runtime <= 0:
				s.Log.Info("film length: Netflix gave none", "item", f.Item.ID, "netflix", id, "type", v.Type)
			default:
				m, from = (v.Runtime+30)/60, "Netflix"
			}
			if m == 0 {
				// asked again soon: Netflix answers once the title is in
				// the country it is asked from (a VPN switched back)
				asked[f.Item.ID] = time.Now().Add(-6*time.Hour + netflixRetry)
			}
		}
		if m <= 0 {
			continue
		}
		if err := s.Store.SetRuntime(ctx, f.Item.ID, m); err == nil {
			s.Log.Info("film length", "from", from, "item", f.Item.ID, "tmdb", f.Item.TMDB, "minutes", m)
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

// correctNetflix gives the open session its own title when it was taken for
// the one before it played again: Netflix since listed another that began
// with the session, and this profile played it meanwhile. splitNetflix is
// for titles that begin later on in it.
func (s *Server) correctNetflix(ctx context.Context, c *netflix.Client, viewed []netflix.Viewed) int {
	if len(viewed) == 0 {
		return 0
	}
	newest := slices.MaxFunc(viewed, func(a, b netflix.Viewed) int { return cmp.Compare(a.DateMS, b.DateMS) })
	sess, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || sess == nil || newest.Started().Sub(sess.StartedAt).Abs() > netflix.Window {
		return 0
	}
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil || len(items) != 1 {
		return 0
	}
	// only what could be that guess: any other title was read or chosen by you
	before, err := s.Store.ItemsBefore(ctx, sess)
	if err != nil || len(before) == 0 || !before[len(before)-1].SameTitle(items[0].Identity) {
		return 0
	}
	it, err := netflix.Resolve(ctx, c, s.Ident, newest)
	if err != nil {
		s.Log.Warn("Netflix", "title", newest.Title, "err", err)
		return 0
	}
	if it == nil || it.SameTitle(items[0].Identity) ||
		len(s.netflixPlayed(ctx, c, []netflix.Pair{{Session: sess, Viewed: newest}})) == 0 {
		return 0
	}
	if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
		s.Log.Warn("Netflix", "session", sess.ID, "err", err)
		return 0
	}
	s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "netflix", "instead_of", items[0].Title)
	return 1
}

// splitNetflix: Netflix moved on to another title inside the session that
// is playing (an autoplay, or another movie or documentary picked from the
// menu, which a box running Netflix does not show): its newest entry started
// after the session did. The session is split there onto that title, as
// the autoplay split would.
func (s *Server) splitNetflix(ctx context.Context, c *netflix.Client, viewed []netflix.Viewed) int {
	if len(viewed) == 0 {
		return 0
	}
	newest := viewed[0]
	for _, v := range viewed {
		if v.DateMS > newest.DateMS {
			newest = v
		}
	}
	sess, err := s.openMine(ctx, netflix.Apps, newest.Started().Add(-netflix.Window))
	if err != nil || sess == nil {
		return 0
	}
	key := fmt.Sprintf("%d/%d", sess.ID, newest.DateMS)
	s.mu.Lock()
	if s.splitDone == nil {
		s.splitDone = map[string]bool{}
	}
	done := s.splitDone[key]
	s.mu.Unlock()
	if done {
		return 0
	}
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil || len(items) == 0 {
		return 0 // unidentified: the usual matching names it
	}
	it, err := netflix.Resolve(ctx, c, s.Ident, newest)
	if err != nil {
		s.Log.Warn("Netflix", "title", newest.Title, "err", err)
		return 0 // asked again next round
	}
	s.mu.Lock()
	s.splitDone[key] = true
	s.mu.Unlock()
	if it == nil || items[len(items)-1].SameTitle(it.Identity) {
		return 0
	}
	// split where the new title started, not when Netflix got around to listing it
	ns, err := s.Store.SplitNextAt(ctx, sess.ID, *it, s.Config.Sinks, newest.Started(), time.Now())
	if err != nil {
		s.Log.Warn("Netflix split", "session", sess.ID, "err", err)
		return 0
	}
	s.Log.Info("Netflix moved on to another title", "session", sess.ID, "new", ns.ID, "title", it.Title, "season", it.Season, "episode", it.Episode)
	return 1
}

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
