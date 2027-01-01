package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/discover"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// DeviceHooks are what the setup screen needs from the running server;
// any may be nil (tests, or a server without devices).
type DeviceHooks struct {
	States        func() map[int64]DeviceState
	Scan          func(ctx context.Context) ([]FoundDevice, error)
	Add           func(ctx context.Context, kind, host, name string) (int64, error)
	SetTest       func(ctx context.Context, id int64, test bool) error
	RemoveBrowser func(ctx context.Context, id int64) error
	// UnlinkApp ends the link of MiSalaTV's app on that TV or phone: its
	// token stops working (it links again with a code)
	UnlinkApp      func(ctx context.Context, id int64) error
	ConnectNetflix func() error
	NetflixStatus  func(ctx context.Context) NetflixStatus
	ConnectPrime   func(pick bool) error // pick: choose the profile in the window
	PrimeStatus    func(ctx context.Context) PrimeStatus
	ConfirmPrime   func() error
	StartSignIn    func(ctx context.Context, service string) (SignIn, error)
	SignInStatus   func(service string) SignIn
	SignOut        func(ctx context.Context, service string) error
}

// SignIn is a Trakt or Simkl sign-in with a code.
type SignIn struct {
	Service string `json:"service"`
	// State: idle | waiting (for you to type the code) | connected |
	// expired | error.
	State     string    `json:"state"`
	UserCode  string    `json:"user_code,omitempty"`
	URL       string    `json:"url,omitempty"`    // where to type it
	Direct    string    `json:"direct,omitempty"` // the same page with the code already in
	QR        string    `json:"qr,omitempty"`     // a QR image that opens it (Plex)
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	Account   string    `json:"account,omitempty"`
	Error     string    `json:"error,omitempty"`
}

func (a *API) startSignIn(w http.ResponseWriter, r *http.Request) {
	if a.Devices.StartSignIn == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var req struct{}
	if !readJSON(w, r, &req) {
		return
	}
	st, err := a.Devices.StartSignIn(r.Context(), r.PathValue("service"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, st)
}

func (a *API) signInStatus(w http.ResponseWriter, r *http.Request) {
	if a.Devices.SignInStatus == nil {
		writeJSON(w, SignIn{Service: r.PathValue("service"), State: "idle"})
		return
	}
	writeJSON(w, a.Devices.SignInStatus(r.PathValue("service")))
}

func (a *API) signOut(w http.ResponseWriter, r *http.Request) {
	if a.Devices.SignOut == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	if err := a.Devices.SignOut(r.Context(), r.PathValue("service")); err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, SignIn{Service: r.PathValue("service"), State: "idle"})
}

// DeviceState is what a device is doing now.
type DeviceState struct {
	// State: playing | paused | idle | off, or "waiting" before the first
	// answer (a new TV waiting for you to accept the connection on it).
	State string    `json:"state"`
	Since time.Time `json:"since,omitzero"`
	App   string    `json:"app,omitempty"`
	// Model is what the TV or box says it is ("OLED65C1PUB", "Xiaomi MIBOX4").
	Model string `json:"model,omitempty"`
	// AppLinked: MiSalaTV's app on it is linked (it can be unlinked)
	AppLinked bool `json:"app_linked,omitempty"`
	// AppVersion is the version of MiSalaTV's app or extension on it, once
	// it said it
	AppVersion string `json:"app_version,omitempty"`
}

// FoundDevice is a TV or box seen on the network.
type FoundDevice struct {
	discover.Found
	AddedAs string `json:"added_as,omitempty"` // the name it has in MiSalaTV, when already added
}

// NetflixStatus is the Netflix connection.
type NetflixStatus struct {
	Enabled    bool       `json:"enabled"` // Netflix identification is on in the settings
	Saved      bool       `json:"saved"`   // a session is saved
	SavedAt    *time.Time `json:"saved_at,omitempty"`
	Profile    string     `json:"profile,omitempty"` // read with the saved session: it works
	Connecting bool       `json:"connecting"`
	Message    string     `json:"message,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// PrimeStatus is the Prime Video connection.
type PrimeStatus struct {
	Saved      bool       `json:"saved"` // a session is saved
	SavedAt    *time.Time `json:"saved_at,omitempty"`
	Works      bool       `json:"works"`                // the watch history opens with it
	Profiles   []string   `json:"profiles,omitempty"`   // the account's
	Reading    string     `json:"reading,omitempty"`    // the profile whose history is read
	Profile    string     `json:"profile,omitempty"`    // the profile the saved session reads
	Confirmed  bool       `json:"confirmed"`            // you said it is the TV's (or there is only one)
	Unmatched  int        `json:"unmatched"`            // TV sessions not in its history: another profile?
	Resting    bool       `json:"resting,omitempty"`    // Amazon ended the session; it comes back by itself when a title is missing
	LastRead   *time.Time `json:"last_read,omitempty"`  // the history, last read
	NextRead   *time.Time `json:"next_read,omitempty"`  // and about when it is read again
	WaitUntil  *time.Time `json:"wait_until,omitempty"` // Amazon refused: not asked before this
	Picking    bool       `json:"picking"`              // the window is open to choose the profile
	Connecting bool       `json:"connecting"`
	Message    string     `json:"message,omitempty"`
	Error      string     `json:"error,omitempty"`
}

func (a *API) connectPrime(w http.ResponseWriter, r *http.Request) {
	if a.Devices.ConnectPrime == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Pick bool `json:"pick"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := a.Devices.ConnectPrime(req.Pick); err != nil {
		a.fail(w, err)
		return
	}
	a.primeStatus(w, r)
}

func (a *API) confirmPrime(w http.ResponseWriter, r *http.Request) {
	if a.Devices.ConfirmPrime == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var req struct{}
	if !readJSON(w, r, &req) {
		return
	}
	if err := a.Devices.ConfirmPrime(); err != nil {
		a.fail(w, err)
		return
	}
	a.primeStatus(w, r)
}

func (a *API) primeStatus(w http.ResponseWriter, r *http.Request) {
	if a.Devices.PrimeStatus == nil {
		writeJSON(w, PrimeStatus{})
		return
	}
	writeJSON(w, a.Devices.PrimeStatus(r.Context()))
}

// crossSite says whether another site's page sent this request: a read that
// does real work is not for it, even though it cannot see the answer.
func crossSite(r *http.Request) bool { return r.Header.Get("Sec-Fetch-Site") == "cross-site" }

func (a *API) scan(w http.ResponseWriter, r *http.Request) {
	if crossSite(r) {
		http.Error(w, "not from another site", http.StatusForbidden)
		return
	}
	if a.Devices.Scan == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	found, err := a.Devices.Scan(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, found)
}

func (a *API) addDevice(w http.ResponseWriter, r *http.Request) {
	if a.Devices.Add == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Kind string `json:"kind"`
		Host string `json:"host"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	id, err := a.Devices.Add(r.Context(), req.Kind, req.Host, req.Name)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, map[string]int64{"id": id})
}

// setDeviceTest puts a device in test mode (kept apart) or back in yours.
func (a *API) setDeviceTest(w http.ResponseWriter, r *http.Request) {
	if a.Devices.SetTest == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Test bool `json:"test"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := a.Devices.SetTest(r.Context(), id, req.Test); err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"test": req.Test})
}

// renameBrowser gives a browser the name it is shown with ("" = the one it
// was linked as).
func (a *API) renameBrowser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	if len([]rune(name)) > 40 {
		badRequest(w, "names are up to 40 characters")
		return
	}
	switch err := a.Store.RenameBrowser(r.Context(), id, name); {
	case errors.Is(err, store.ErrNoBrowser):
		http.NotFound(w, r)
	case err != nil:
		a.fail(w, err)
	default:
		writeJSON(w, map[string]string{"name": name})
	}
}

// removeBrowser unlinks a browser (its history stays).
func (a *API) removeBrowser(w http.ResponseWriter, r *http.Request) {
	if a.Devices.RemoveBrowser == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := a.Devices.RemoveBrowser(r.Context(), id); err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"removed": true})
}

// unlinkApp ends the link of a TV's or phone's MiSalaTV app.
func (a *API) unlinkApp(w http.ResponseWriter, r *http.Request) {
	if a.Devices.UnlinkApp == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := a.Devices.UnlinkApp(r.Context(), id); err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"unlinked": true})
}

func (a *API) connectNetflix(w http.ResponseWriter, r *http.Request) {
	if a.Devices.ConnectNetflix == nil {
		http.Error(w, "not available", http.StatusServiceUnavailable)
		return
	}
	var req struct{}
	if !readJSON(w, r, &req) {
		return
	}
	if err := a.Devices.ConnectNetflix(); err != nil {
		a.fail(w, err)
		return
	}
	a.netflixStatus(w, r)
}

func (a *API) netflixStatus(w http.ResponseWriter, r *http.Request) {
	if a.Devices.NetflixStatus == nil {
		writeJSON(w, NetflixStatus{})
		return
	}
	writeJSON(w, a.Devices.NetflixStatus(r.Context()))
}
