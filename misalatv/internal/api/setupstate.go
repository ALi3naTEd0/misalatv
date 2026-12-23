package api

import (
	"context"
	"errors"
	"net/http"
)

// SetupHooks connect the setup assistant to the running server; any may be nil.
type SetupHooks struct {
	// Needed is cheap: a first run that has not been finished yet.
	Needed func(ctx context.Context) bool
	State  func(ctx context.Context) SetupState
	// Apply checks and saves a change; the server restarts by itself
	// afterwards to use it (the dashboard is back within a second or two).
	Apply func(ctx context.Context, ch SetupChange) (SetupState, error)
}

// SetupState is what the assistant shows.
type SetupState struct {
	Needed   bool   `json:"needed"`
	Language string `json:"language"` // TMDB language set ("" = TMDB's English)
	Region   string `json:"region"`   // set by you ("" = worked out)
	Country  string `json:"country"`  // the country in use
	TMDB     struct {
		Set     bool `json:"set"`      // a key of yours
		BuiltIn bool `json:"built_in"` // this build carries MiSalaTV's own key
	} `json:"tmdb"`
	Plex    PlexSetup `json:"plex"`
	Netflix bool      `json:"netflix"`
	Trakt   SinkSetup `json:"trakt"`
	Simkl   SinkSetup `json:"simkl"`
	// Discord: what you watch as your Discord status. Connected: the
	// Discord app is open on this computer and showing it.
	Discord struct {
		On        bool `json:"on"`
		Connected bool `json:"connected"`
	} `json:"discord"`
	// WatchedPercent is how much of the runtime counts as watched (80, 85, 90).
	WatchedPercent int `json:"watched_percent"`
	// VPN: you can set your connection to another country, so a service's
	// catalog there counts as yours (your list, Where to watch).
	VPN bool `json:"vpn"`
}

// PlexSetup is the Plex server.
type PlexSetup struct {
	On    bool   `json:"on"`    // set up, with a token
	URL   string `json:"url"`   // set, or where one answered
	Found bool   `json:"found"` // a server answers at URL
	// Account: your Plex account is connected, so a Plex title on the box
	// is matched exactly on the servers it plays from (yours or shared).
	Account bool   `json:"account,omitempty"`
	Error   string `json:"error,omitempty"` // why the last check failed
}

// SinkSetup is Trakt or Simkl.
type SinkSetup struct {
	On        bool   `json:"on"`        // identified titles go there
	Available bool   `json:"available"` // a sign-in MiSalaTV can use was found
	Via       string `json:"via,omitempty"`
	Note      string `json:"note,omitempty"` // why it is not available
	// CanSignIn: this copy has MiSalaTV's own app for the service, so it
	// can sign in with a code (Connect). Own: signed in that way.
	CanSignIn bool   `json:"can_sign_in"`
	Own       bool   `json:"own,omitempty"`
	Account   string `json:"account,omitempty"`
	// Live: follows playback as it happens (scrobble, "watching now");
	// otherwise each title goes when you finish it.
	Live bool `json:"live"`
	// Reconnect: signed in, but without leave to send (an older Simkl
	// sign-in made read-only): Connect again to fix it.
	Reconnect bool `json:"reconnect,omitempty"`
}

// SetupChange is one step's answer; nil fields are left as they are.
type SetupChange struct {
	Language *string `json:"language"`
	Region   *string `json:"region"`
	TMDBKey  *string `json:"tmdb_key"`
	Plex     *struct {
		URL    string `json:"url"`
		Token  string `json:"token"`  // "" with Detect: read it from Plex's own settings
		Detect bool   `json:"detect"` // look for the server and its token on this computer
		Off    bool   `json:"off"`
	} `json:"plex"`
	Netflix *bool `json:"netflix"`
	Trakt   *bool `json:"trakt"`
	Simkl   *bool `json:"simkl"`
	// LiveTrakt / LiveSimkl turn live scrobbling on or off for each.
	Discord        *bool `json:"discord"`
	LiveTrakt      *bool `json:"live_trakt"`
	LiveSimkl      *bool `json:"live_simkl"`
	WatchedPercent *int  `json:"watched_percent"`
	VPN            *bool `json:"vpn"`
	// AutoUpdate: MiSalaTV updates by itself (shown in About).
	AutoUpdate *bool `json:"auto_update"`
	Done       bool  `json:"done"` // the assistant was finished
}

// ErrSetup is a change the assistant cannot use; the message says why.
type ErrSetup struct{ Msg string }

func (e ErrSetup) Error() string { return e.Msg }

func (a *API) setupState(w http.ResponseWriter, r *http.Request) {
	if a.Setup.State == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, a.Setup.State(r.Context()))
}

func (a *API) applySetup(w http.ResponseWriter, r *http.Request) {
	if a.Setup.Apply == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var ch SetupChange
	if !readJSON(w, r, &ch) {
		return
	}
	st, err := a.Setup.Apply(r.Context(), ch)
	var bad ErrSetup
	if errors.As(err, &bad) {
		badRequest(w, bad.Msg)
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, st)
}
