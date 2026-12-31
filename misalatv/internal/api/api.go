// Package api is the dashboard's JSON API, served by the MiSalaTV binary.
// It turns what the store keeps into what a person reads: quality in plain
// words ("4K UHD · HEVC · Dolby Vision", no "SDR"), when what plays will end
// by the server's clock, and links to IMDb, TMDB and Trakt from the IDs.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/links"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/update"
)

// API serves /api/v1.
type API struct {
	markMu   sync.Mutex
	markRev  string // the history the mark was last worked out from
	markPast string
	Store    *store.Store
	Ident    *identify.Identifier // nil without a TMDB key: no search, identify or up next
	// Links finds where titles open in each service's app (nil: cards
	// open the app only).
	Links interface {
		Links(ctx context.Context, refs []links.Ref) map[links.Ref]map[string]string
	}
	Version  string
	Sinks    []string // destinations set up ("trakt", "simkl")
	ReadOnly bool
	Presence string // Discord status: on | dry-run | off
	// NetflixProfile names the profile of MiSalaTV's Netflix connection;
	// nil when Netflix is not connected.
	NetflixProfile func(ctx context.Context) (string, error)
	Devices        DeviceHooks
	Setup          SetupHooks
	Log            *slog.Logger
	Now            func() time.Time // tests set it
	TestMode       bool             // the test_mode setting
	// LiveExtra adds what plays without a recorded session (Plex) to
	// /api/v1/now; nil = none.
	LiveExtra func(ctx context.Context) []Session
	// PlexLinked says whether a Plex server is linked now (nil: always).
	PlexLinked func() bool
	// AutoIdentify runs automatic identification for one session now (the
	// Auto button); nil = not offered.
	AutoIdentify func(ctx context.Context, sessionID int64) (AutoResult, error)
	// Paused says whether a recorded session's device is paused right now,
	// so the dashboard stops its clock.
	Paused func(sessionID int64) bool
	// InAd says whether a recorded session is in an ad break right now.
	InAd func(sessionID int64) bool
	// LiveDuration is the length of what an open session plays, from its
	// device, when the device says it exactly (a browser's video); nil else.
	LiveDuration func(sessionID int64) *time.Duration
	// UI is the dashboard build served with the API (web.Build).
	UI string
	// Live are the live (scrobbling) destinations; DiscordLive reports
	// whether Discord is connected (nil: never).
	Live        []string
	DiscordLive func() bool
	// RemoteWaiting counts devices asking to come in (nil: no remote access).
	RemoteWaiting func() int
	// Backup downloads and restores the history; zero = not offered.
	Backup BackupHooks
	// Update says whether a newer MiSalaTV is out; UpdateNow puts it in
	// place. nil on a hand build.
	Update    func(ctx context.Context) update.State
	UpdateNow func() error
	// CheckUpdate looks for a newer one now.
	CheckUpdate func(context.Context) error
	// Cloud says whether this MiSalaTV is linked to a misala.tv account.
	Cloud func(ctx context.Context) *CloudLink

	// Seen lists what your destinations say you watched ("movie:1",
	// "show:2"), from before MiSalaTV recorded; nil = none.
	Seen func(ctx context.Context) map[string]bool
	// WatchedShows lists the shows you watched, as Trakt and Simkl have
	// them; nil = none is used. What it got comes with the error.
	WatchedShows func(ctx context.Context) ([]sink.WatchedShow, error)
	elsewhere    watchedElsewhere
	// InPlex lists what is on your own Plex server ("movie:1", "show:2");
	// nil = none.
	InPlex func(ctx context.Context) map[string]bool

	// ProfileRead says which profile history an app's sessions are matched
	// against ("Netflix", "Prime Video") and when it was last read; "" =
	// none. A session that ended well before that read and is still not
	// identified is not in your profile: probably someone else's.
	ProfileRead func(appID string) (service string, at time.Time)

	// ForgetPlayback drops the "continue watching" progress a destination
	// keeps for items of a session hidden as not yours; nil = none.
	ForgetPlayback func(items []model.Item)

	// Lists are your lists elsewhere (Trakt, Simkl, Plex), read for "your
	// list"; nil = only the one kept in MiSalaTV.
	Lists func() []sink.Lister

	// Raters are the destinations that keep ratings (Trakt, Simkl); nil =
	// none. Their ratings are read for For you; yours go to them only when
	// you turn it on in Settings.
	Raters func() []sink.Rater

	// TraktPage finds a title's own page on trakt.tv (see openTrakt); nil
	// = Trakt's search page.
	TraktPage func(ctx context.Context, kind string, tmdb, season, episode int) (string, error)

	fy  forYouCache
	tp  traktPages
	rc  ratingsCache
	ij  sync.Mutex
	job *importJob
	wl  listCache // suggestions, computed at most every few hours
}

func (a *API) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Handler returns the API's routes.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", a.status)
	mux.HandleFunc("GET /api/v1/now", a.nowPlaying)
	mux.HandleFunc("GET /api/v1/open/trakt", a.openTrakt)
	mux.HandleFunc("GET /api/v1/history", a.history)
	mux.HandleFunc("GET /api/v1/sessions/{id}", a.session)
	mux.HandleFunc("POST /api/v1/sessions/{id}/identify", a.identifySession)
	mux.HandleFunc("POST /api/v1/sessions/{id}/auto", a.autoIdentify)
	mux.HandleFunc("POST /api/v1/sessions/{id}/hidden", a.hideSession)
	mux.HandleFunc("POST /api/v1/sessions/{id}/finished", a.finishSession)
	mux.HandleFunc("GET /api/v1/search", a.search)
	mux.HandleFunc("GET /api/v1/shows/{tmdb}", a.show)
	mux.HandleFunc("GET /api/v1/shows/{tmdb}/seasons/{n}", a.season)
	mux.HandleFunc("GET /api/v1/insights", a.insights)
	mux.HandleFunc("GET /api/v1/upnext", a.upNext)
	mux.HandleFunc("GET /api/v1/art/{kind}/{tmdb}", a.art)
	mux.HandleFunc("GET /api/v1/facts/{kind}/{tmdb}", a.facts)
	mux.HandleFunc("POST /api/v1/upnext/{tmdb}/hide", a.hideUpNext)
	mux.HandleFunc("GET /api/v1/foryou", a.forYou)
	mux.HandleFunc("GET /api/v1/news", a.news)
	mux.HandleFunc("GET /api/v1/watchlist", a.watchlist)
	mux.HandleFunc("POST /api/v1/watchlist", a.addToList)
	mux.HandleFunc("DELETE /api/v1/watchlist/{kind}/{tmdb}", a.removeFromList)
	mux.HandleFunc("GET /api/v1/queue", a.queue)
	mux.HandleFunc("POST /api/v1/queue", a.enqueue)
	mux.HandleFunc("PUT /api/v1/queue/order", a.orderQueue)
	mux.HandleFunc("DELETE /api/v1/queue/{kind}/{tmdb}", a.dequeue)
	mux.HandleFunc("GET /api/v1/recap", a.recap)
	mux.HandleFunc("GET /api/v1/where/{kind}/{tmdb}", a.where)
	mux.HandleFunc("POST /api/v1/foryou/{kind}/{tmdb}/hide", a.hideForYou)
	mux.HandleFunc("GET /api/v1/services", a.services)
	mux.HandleFunc("PUT /api/v1/services/{key}", a.putService)
	mux.HandleFunc("POST /api/v1/services", a.addService)
	mux.HandleFunc("DELETE /api/v1/services/{key}", a.removeService)
	mux.HandleFunc("PUT /api/v1/settings/{key}", a.putSetting)
	mux.HandleFunc("GET /api/v1/setup", a.setupState)
	mux.HandleFunc("PUT /api/v1/setup", a.applySetup)
	mux.HandleFunc("GET /api/v1/setup/scan", a.scan)
	mux.HandleFunc("POST /api/v1/setup/devices", a.addDevice)
	mux.HandleFunc("PUT /api/v1/devices/{id}/test", a.setDeviceTest)
	mux.HandleFunc("PUT /api/v1/devices/{id}/name", a.renameBrowser)
	mux.HandleFunc("DELETE /api/v1/devices/{id}", a.removeBrowser)
	mux.HandleFunc("DELETE /api/v1/devices/{id}/app", a.unlinkApp)
	mux.HandleFunc("GET /api/v1/netflix", a.netflixStatus)
	mux.HandleFunc("POST /api/v1/netflix/connect", a.connectNetflix)
	mux.HandleFunc("GET /api/v1/prime", a.primeStatus)
	mux.HandleFunc("POST /api/v1/prime/connect", a.connectPrime)
	mux.HandleFunc("POST /api/v1/prime/confirm", a.confirmPrime)
	mux.HandleFunc("POST /api/v1/signin/{service}", a.startSignIn)
	mux.HandleFunc("GET /api/v1/signin/{service}", a.signInStatus)
	mux.HandleFunc("DELETE /api/v1/signin/{service}", a.signOut)
	mux.HandleFunc("GET /api/v1/ratings", a.ratings)
	mux.HandleFunc("PUT /api/v1/ratings/{kind}/{tmdb}", a.rate)
	mux.HandleFunc("DELETE /api/v1/ratings/{kind}/{tmdb}", a.unrate)
	mux.HandleFunc("GET /api/v1/import", a.importState)
	mux.HandleFunc("POST /api/v1/import", a.startImport)
	mux.HandleFunc("DELETE /api/v1/import/{source}", a.removeImport)
	mux.HandleFunc("GET /api/v1/export/letterboxd.csv", a.letterboxd)
	mux.HandleFunc("GET /api/v1/export/history.csv", a.historyCSV)
	mux.HandleFunc("GET /api/v1/backup", a.backup)
	mux.HandleFunc("POST /api/v1/update", a.updateNow)
	mux.HandleFunc("POST /api/v1/update/check", a.checkUpdate)
	mux.HandleFunc("POST /api/v1/restore", a.restore)
	return mux
}

// Status is what the dashboard shows in its corner: version, clock, setup.
type Status struct {
	Version    string    `json:"version"`
	ServerTime time.Time `json:"server_time"`
	Sinks      []string  `json:"sinks"`
	ReadOnly   bool      `json:"read_only"`
	Devices    []Device  `json:"devices"`
	// TestMode: Settings shows each device's "Test mode" switch (the
	// test_mode setting, or a device already in test mode).
	TestMode bool `json:"test_mode,omitempty"`
	Identify bool `json:"identify"` // search and identify work (a TMDB key is set)
	// Discord is the Discord status: "on" (shown), "dry-run" (worked out,
	// not shown, while the old dashboard owns it) or "off".
	Discord string `json:"discord"`
	// SetupNeeded: a first run; the dashboard opens the setup assistant.
	SetupNeeded bool `json:"setup_needed,omitempty"`
	// UI is the dashboard build the server has; a page running another one
	// reloads itself.
	UI string `json:"ui,omitempty"`
	// Live are the destinations that follow playback as it happens;
	// DiscordLive says the Discord app is open and showing your status.
	Live        []string `json:"live"`
	DiscordLive bool     `json:"discord_live,omitempty"`
	// RemoteWaiting: phones or tablets asking to come in (remote access).
	RemoteWaiting int `json:"remote_waiting,omitempty"`
	// Update is how this copy gets new versions, and whether one is out;
	// absent on a hand build.
	Update *update.State `json:"update,omitempty"`
	// Cloud: linked to a misala.tv account (shown in the menu).
	Cloud *CloudLink `json:"cloud,omitempty"`
}

// CloudLink is the misala.tv link, as the menu shows it.
type CloudLink struct {
	State   string `json:"state"` // off | waiting | linked
	Account string `json:"account,omitempty"`
	Relay   bool   `json:"relay,omitempty"` // reachable from misala.tv now
	Name    string `json:"name,omitempty"`  // this computer, as the account lists it
}

// Device is a TV, box or server.
type Device struct {
	ID    int64        `json:"id"`
	Kind  string       `json:"kind"`
	Name  string       `json:"name"`
	State *DeviceState `json:"state,omitempty"` // TVs and boxes being listened to
	// Linked is the name it was linked as, when you gave it another.
	Linked string `json:"linked,omitempty"`
	// Test: in test mode, its sessions kept apart from yours.
	Test bool `json:"test,omitempty"`
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	devs, err := a.Store.Devices(r.Context(), store.LocalUserID)
	if err != nil {
		a.fail(w, err)
		return
	}
	tests, err := a.Store.Devices(r.Context(), store.TestUserID)
	if err != nil {
		a.fail(w, err)
		return
	}
	st := Status{Version: a.Version, ServerTime: a.now(), Sinks: a.Sinks, ReadOnly: a.ReadOnly, Devices: []Device{},
		Identify: a.Ident != nil, Discord: a.Presence, UI: a.UI, Live: a.Live}
	if st.Live == nil {
		st.Live = []string{}
	}
	if a.DiscordLive != nil {
		st.DiscordLive = a.DiscordLive()
	}
	if a.RemoteWaiting != nil {
		st.RemoteWaiting = a.RemoteWaiting()
	}
	if a.Update != nil {
		u := a.Update(r.Context())
		st.Update = &u
	}
	if a.Cloud != nil {
		st.Cloud = a.Cloud(r.Context())
	}
	st.TestMode = a.TestMode
	if st.Discord == "" {
		st.Discord = "off"
	}
	if st.Sinks == nil {
		st.Sinks = []string{}
	}
	if a.Setup.Needed != nil {
		st.SetupNeeded = a.Setup.Needed(r.Context())
	}
	var states map[int64]DeviceState
	if a.Devices.States != nil {
		states = a.Devices.States()
	}
	for _, d := range devs {
		tests[d.ID] = d // the same loop for both profiles
	}
	for _, d := range tests {
		// a kind this version does not read, and a Plex server you
		// unlinked: their sessions stay in the history, unlisted here
		if (d.Kind != "plex" && !config.Reads(d.Kind)) || (d.Kind == "plex" && a.PlexLinked != nil && !a.PlexLinked()) {
			continue
		}
		// a browser you removed, or players you turned off, are not listened to any more: same
		if _, on := states[d.ID]; (d.Kind == "browser" || d.Kind == "player") && states != nil && !on {
			continue
		}
		_, mine := devs[d.ID]
		dv := Device{ID: d.ID, Kind: d.Kind, Name: d.Name, Linked: d.Linked, Test: !mine}
		if x, ok := states[d.ID]; ok {
			dv.State = &x
		}
		st.Devices = append(st.Devices, dv)
		st.TestMode = st.TestMode || dv.Test
	}
	sort.Slice(st.Devices, func(i, j int) bool { return st.Devices[i].ID < st.Devices[j].ID })
	writeJSON(w, st)
}

func (a *API) updateNow(w http.ResponseWriter, r *http.Request) {
	if a.UpdateNow == nil {
		badRequest(w, "nothing to update here")
		return
	}
	if err := a.UpdateNow(); err != nil {
		badRequest(w, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkUpdate looks for a newer MiSalaTV now: About asks when it opens.
func (a *API) checkUpdate(w http.ResponseWriter, r *http.Request) {
	if a.CheckUpdate != nil {
		if err := a.CheckUpdate(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) nowPlaying(w http.ResponseWriter, r *http.Request) {
	user, test := store.LocalUserID, r.URL.Query().Get("profile") == "test" // devices in test mode
	if test {
		user = store.TestUserID
	}
	sessions, err := a.Store.OpenSessions(r.Context(), user)
	if err != nil {
		a.fail(w, err)
		return
	}
	out, err := a.sessionsView(r.Context(), sessions, true)
	if err != nil {
		a.fail(w, err)
		return
	}
	if a.Paused != nil {
		for i := range out.Sessions {
			out.Sessions[i].Paused = a.Paused(out.Sessions[i].ID)
		}
	}
	if a.InAd != nil {
		for i := range out.Sessions {
			out.Sessions[i].Ad = a.InAd(out.Sessions[i].ID)
		}
	}
	if a.LiveExtra != nil && !test { // what plays without a recorded session (Plex)
		extra := a.LiveExtra(r.Context())
		if len(extra) > 0 {
			// a linked Plex server tells what Plex plays, with exact IDs: the
			// box's own Plex session is the same viewing
			kept := out.Sessions[:0]
			for _, s := range out.Sessions {
				if s.App.ID != "com.plexapp.android" && s.App.ID != "com.edde746.plezy" {
					kept = append(kept, s)
				}
			}
			out.Sessions = kept
		}
		out.Sessions = append(out.Sessions, extra...)
	}
	mainFirst(out.Sessions)
	out.Rev, _ = a.Store.Revision(r.Context())
	writeJSON(w, out)
}

// mainFirst puts first what the screens with room for one title show (the
// phone's widget, the dashboard's top): playing before paused, then a title
// that is known before one that is not (a music video on the phone does not
// hide the film on the TV). The rest keeps its order, newest first.
func mainFirst(list []Session) {
	rank := func(s Session) int {
		r := 0
		if s.Paused {
			r += 2
		}
		if len(s.Items) == 0 {
			r++
		}
		return r
	}
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i]) < rank(list[j]) })
}

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	days := 7
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			http.Error(w, "days must be 1-3650", http.StatusBadRequest)
			return
		}
		days = n
	}
	user := store.LocalUserID
	if r.URL.Query().Get("profile") == "test" { // devices in test mode
		user = store.TestUserID
	}
	sessions, err := a.Store.SessionsSince(r.Context(), user, a.now().AddDate(0, 0, -days))
	if err != nil {
		a.fail(w, err)
		return
	}
	a.writeSessions(w, r.Context(), sessions, false)
}

// What MiSalaTV's mark says, beside the clock and in the dashboard
// (mark.svelte.ts): something plays, something waits for you, or neither.
const (
	MarkOn   = "on"
	MarkAsk  = "ask"
	MarkRest = "rest"
)

// Mark is what the mark says now. Playing goes first: what waits for you
// can wait until it ends.
func (a *API) Mark(ctx context.Context) (string, error) {
	open, err := a.Store.OpenSessions(ctx, store.LocalUserID)
	if err != nil {
		return "", err
	}
	now, err := a.sessionsView(ctx, open, true)
	if err != nil {
		return "", err
	}
	if len(now.Sessions) > 0 || (a.LiveExtra != nil && len(a.LiveExtra(ctx)) > 0) {
		return MarkOn, nil
	}
	// asked every few seconds: the history is read again only once it changes
	rev, err := a.Store.Revision(ctx)
	if err != nil {
		return "", err
	}
	a.markMu.Lock()
	defer a.markMu.Unlock()
	if a.markPast != "" && a.markRev == rev {
		return a.markPast, nil
	}
	list, err := a.Store.SessionsSince(ctx, store.LocalUserID, a.now().AddDate(0, 0, -30))
	if err != nil {
		return "", err
	}
	past, err := a.sessionsView(ctx, list, false)
	if err != nil {
		return "", err
	}
	a.markRev, a.markPast = rev, MarkRest
	if slices.ContainsFunc(past.Sessions, needsYou) {
		a.markPast = MarkAsk
	}
	return a.markPast, nil
}

// needsYou says whether a session waits for you, as the dashboard counts
// them (needsYou in store.svelte.ts): a guess to confirm, a title to pick or
// a send that failed.
func needsYou(s Session) bool {
	if s.Hidden != "" {
		return false
	}
	if len(s.Items) == 0 {
		return !s.Open && s.PlayedSecs >= 300
	}
	return slices.ContainsFunc(s.Items, func(it Item) bool {
		if it.Guessed {
			return true
		}
		for _, d := range it.Deliveries {
			if d.Status == "error" {
				return true
			}
		}
		return false
	})
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sess, err := a.Store.Session(r.Context(), id)
	if errors.Is(err, store.ErrNoSession) || (err == nil && !ownProfile(sess.UserID)) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	devs, err := a.knownDevices(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	v, err := a.view(r.Context(), sess, devs)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, v)
}

// Sessions is a list response, stamped with the server's clock so the
// dashboard computes elapsed and remaining time against it, not the phone's.
type Sessions struct {
	ServerTime time.Time `json:"server_time"`
	Sessions   []Session `json:"sessions"`
	// Rev (on /now) changes when the history changes: an open dashboard
	// reloads it then instead of waiting for its next round.
	Rev string `json:"rev,omitempty"`
}

func (a *API) writeSessions(w http.ResponseWriter, ctx context.Context, list []*model.Session, onlyShown bool) {
	out, err := a.sessionsView(ctx, list, onlyShown)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, out)
}

func (a *API) sessionsView(ctx context.Context, list []*model.Session, onlyShown bool) (Sessions, error) {
	out := Sessions{ServerTime: a.now(), Sessions: []Session{}}
	devs, err := a.knownDevices(ctx)
	if err != nil {
		return out, err
	}
	peeks, err := a.Store.Glimpses(ctx, store.LocalUserID)
	if err != nil {
		return out, err
	}
	for _, s := range list {
		if onlyShown && s.Hidden != model.Shown {
			continue
		}
		v, err := a.view(ctx, s, devs)
		if err != nil {
			return out, err
		}
		for i := range v.Items {
			v.Items[i].Peek = peeks[v.Items[i].ID]
		}
		out.Sessions = append(out.Sessions, v)
	}
	return out, nil
}

func (a *API) fail(w http.ResponseWriter, err error) {
	// canceled: the page went away before its answer (closed, or another tab)
	if a.Log != nil && !errors.Is(err, context.Canceled) {
		a.Log.Error("api", "err", err)
	}
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		fmt.Println("api: write:", err)
	}
}

// ownProfile says whether a session is one the dashboard shows: yours, or
// one from a device in test mode (kept apart, on its own tab).
func ownProfile(user int64) bool { return user == store.LocalUserID || user == store.TestUserID }

// knownDevices names the devices of both profiles, yours and the test one.
func (a *API) knownDevices(ctx context.Context) (map[int64]store.Device, error) {
	devs, err := a.Store.Devices(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	tests, err := a.Store.Devices(ctx, store.TestUserID)
	if err != nil {
		return nil, err
	}
	for id, d := range tests {
		devs[id] = d
	}
	return devs, nil
}
