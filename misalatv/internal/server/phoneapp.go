package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// MiSalaTV's app on a phone (androidtv/phone in the repo) links like the
// TV app, with a code you allow here, and then:
//
//   - reports what plays on the phone, as a device of its own (kind
//     "phoneapp"), keeping it while away from home;
//   - hands over a Netflix or Prime Video session you signed in to on the
//     phone, for MiSalaTV to read your viewing activity with (what Connect
//     Netflix does with a window on this computer);
//   - asks a TV with MiSalaTV's app to open a title (the TV picks it up
//     with its next report, within 5 s);
//   - reads what it notifies you of: devices waiting to come in.
const (
	appTVsPath     = "/api/v1/app/tvs"
	appOpenPath    = "/api/v1/app/open"
	appNetflixPath = "/api/v1/app/netflix"
	appPrimePath   = "/api/v1/app/prime"
	appAlertsPath  = "/api/v1/app/alerts"
	appStatusPath  = "/api/v1/app/services"
	appConfirmPath = "/api/v1/app/prime/confirm"
	// appDashPath: the app opens the dashboard inside it with the cookie
	// this gives it (the phone is the only app on the phone)
	appDashPath = "/api/v1/app/dashboard"
	// tvOpenFor: an order not picked up by then is dropped (the TV is off).
	tvOpenFor = time.Minute
)

// TVOpen is a title a phone asks a TV to open.
type TVOpen struct {
	Link    string    `json:"link,omitempty"`
	App     string    `json:"app,omitempty"`
	Service string    `json:"service,omitempty"`
	Title   string    `json:"title,omitempty"`
	At      time.Time `json:"-"`
}

// tvOrders are the titles waiting for each TV, by device name.
type tvOrders struct {
	mu sync.Mutex
	m  map[string][]TVOpen
}

func (o *tvOrders) add(dev string, t TVOpen) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.m == nil {
		o.m = map[string][]TVOpen{}
	}
	o.m[dev] = append(o.m[dev], t)
}

// take drains what waits for dev, dropping what is too old.
func (o *tvOrders) take(dev string, now time.Time) []TVOpen {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []TVOpen
	for _, t := range o.m[dev] {
		if now.Sub(t.At) < tvOpenFor {
			out = append(out, t)
		}
	}
	delete(o.m, dev)
	return out
}

var installID = regexp.MustCompile(`^[a-zA-Z0-9-]{8,64}$`)

// LinkPhoneApp links the app on a phone, allowed with its code. The phone
// is known by the app's install ID (its address changes), and becomes a
// device of its own named after its model; linked again, it keeps it.
func (s *Server) LinkPhoneApp(ctx context.Context, model, install string) (string, string, error) {
	if !installID.MatchString(install) {
		return "", "", errors.New("the phone did not say which install it is: update the app")
	}
	host := "app:" + install
	s.mu.Lock()
	runCtx, wg := s.runCtx, s.wg
	if runCtx == nil {
		s.mu.Unlock()
		return "", "", errors.New("the server is not running")
	}
	var dev *config.Device
	for i := range s.Config.Devices {
		if d := &s.Config.Devices[i]; d.Kind == "phoneapp" && d.Host == host {
			dev = d
			break
		}
	}
	added := dev == nil
	if added {
		taken := map[string]bool{}
		for _, d := range s.Config.Devices {
			taken[strings.ToLower(d.Name)] = true
		}
		name := model
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s %d", model, n)
		}
		s.Config.Devices = append(s.Config.Devices, config.Device{Kind: "phoneapp", Name: name, Host: host})
		dev = &s.Config.Devices[len(s.Config.Devices)-1]
	}
	d, cfg := *dev, *s.Config
	s.mu.Unlock()
	if added {
		if s.ConfigPath != "" {
			if err := cfg.Save(s.ConfigPath); err != nil {
				return "", "", fmt.Errorf("could not save the settings: %w", err)
			}
		}
		if err := s.startDevice(runCtx, wg, d); err != nil {
			return "", "", err
		}
	}
	token, err := s.newAppToken(ctx, d.Name)
	if err != nil {
		return "", "", err
	}
	s.Log.Info("phone app linked", "device", d.Name, "new", added)
	return token, d.Name, nil
}

// newAppToken gives the app of device a new token, replacing its old one.
func (s *Server) newAppToken(ctx context.Context, device string) (string, error) {
	token := randomID(24)
	s.tvMu.Lock()
	defer s.tvMu.Unlock()
	toks := s.tvApps(ctx)
	for h, n := range toks {
		if n == device {
			delete(toks, h)
		}
	}
	toks[hashToken(token)] = device
	b, _ := json.Marshal(toks)
	if err := s.Store.SetSetting(ctx, store.LocalUserID, tvAppsKey, string(b)); err != nil {
		return "", err
	}
	return token, nil
}

// unlinkApp ends the app link of device: its token stops working, and it
// has to be linked again with a code.
func (s *Server) unlinkApp(ctx context.Context, device string) error {
	s.tvMu.Lock()
	defer s.tvMu.Unlock()
	toks := s.tvApps(ctx)
	n := len(toks)
	for h, d := range toks {
		if d == device {
			delete(toks, h)
		}
	}
	if len(toks) == n {
		return nil
	}
	b, _ := json.Marshal(toks)
	return s.Store.SetSetting(ctx, store.LocalUserID, tvAppsKey, string(b))
}

// deviceKind is the kind of the device named name, "" if none.
func (s *Server) deviceKind(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Config.Devices {
		if d.Name == name {
			return d.Kind
		}
	}
	return ""
}

// phoneDevice is the phone app device whose token the request carries.
func (s *Server) phoneDevice(r *http.Request) string {
	if name := s.tvDevice(r); name != "" && s.deviceKind(name) == "phoneapp" {
		return name
	}
	return ""
}

// phoneUses is what a linked phone app may do beyond what a TV reads.
func phoneUses(r *http.Request) bool {
	switch r.Method + " " + r.URL.Path {
	case "GET " + appTVsPath, "POST " + appOpenPath, "POST " + appNetflixPath, "POST " + appPrimePath, "GET " + appAlertsPath, "GET " + appStatusPath, "POST " + appConfirmPath, "POST " + appDashPath, "POST " + appPushPath:
		return true
	}
	return false
}

// appTVs are the TVs with MiSalaTV's app linked: where a phone can send a
// title.
func (s *Server) appTVs(ctx context.Context) []string {
	linked := map[string]bool{}
	s.tvMu.Lock()
	for _, n := range s.tvApps(ctx) {
		linked[n] = true
	}
	s.tvMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, d := range s.Config.Devices {
		if linked[d.Name] && (d.Kind == "tvapp" || d.Kind == "androidtv") {
			out = append(out, d.Name)
		}
	}
	return out
}

func (s *Server) phoneAppRoutes(mux *http.ServeMux) {
	phone := func(h func(w http.ResponseWriter, r *http.Request, dev string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			dev := s.phoneDevice(r)
			if dev == "" {
				http.Error(w, "this phone is not linked: link it again from the app", http.StatusUnauthorized)
				return
			}
			h(w, r, dev)
		}
	}
	mux.HandleFunc("GET "+appTVsPath, phone(func(w http.ResponseWriter, r *http.Request, _ string) {
		writeJSONResp(w, map[string]any{"tvs": s.appTVs(r.Context())})
	}))
	mux.HandleFunc("POST "+appOpenPath, phone(func(w http.ResponseWriter, r *http.Request, dev string) {
		var req struct {
			TV string `json:"tv"`
			TVOpen
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.Link != "" && !strings.HasPrefix(req.Link, "https://") {
			http.Error(w, "only https links open on the TV", http.StatusBadRequest)
			return
		}
		tvs := s.appTVs(r.Context())
		tv := req.TV
		if tv == "" && len(tvs) == 1 {
			tv = tvs[0]
		}
		found := false
		for _, t := range tvs {
			found = found || t == tv
		}
		if !found {
			http.Error(w, "no TV with misala.tv's app by that name", http.StatusNotFound)
			return
		}
		req.TVOpen.At = time.Now()
		s.tvOpen.add(tv, req.TVOpen)
		s.Log.Info("phone sent a title to the TV", "phone", dev, "tv", tv, "title", req.Title)
		writeJSONResp(w, map[string]string{"tv": tv})
	}))
	mux.HandleFunc("POST "+appNetflixPath, phone(func(w http.ResponseWriter, r *http.Request, dev string) {
		in, ok := readCookies(w, r)
		cookies := in.Cookies
		if !ok {
			return
		}
		if cookies["NetflixId"] == "" {
			http.Error(w, "not signed in to Netflix yet", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		c := &netflix.Client{Cookies: func() (map[string]string, string, error) { return cookies, "phone", nil }}
		p, err := c.Profile(ctx)
		if err != nil {
			http.Error(w, "Netflix did not open a profile with that session: pick a profile and try again", http.StatusBadRequest)
			return
		}
		if err := (&netflix.Saved{Cookies: cookies, SavedAt: time.Now(), How: "phone"}).Save(netflix.SessionPath(s.DataDir)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.Log.Info("Netflix connected from a phone", "phone", dev, "profile", p.Name)
		writeJSONResp(w, map[string]string{"profile": p.Name})
	}))
	mux.HandleFunc("POST "+appPrimePath, phone(func(w http.ResponseWriter, r *http.Request, dev string) {
		in, ok := readCookies(w, r)
		if !ok {
			return
		}
		cookies, picked, sites := in.Cookies, in.Picked, amazonSites(in.Sites)
		// Amazon is not asked here: the identify loop reads the history at
		// its own pace (it refuses quick repeats)
		// picked: you chose the profile in Prime's own menu on the phone
		saved := prime.Saved{Cookies: cookies, Sites: sites, SavedAt: time.Now(), ConnectedAt: time.Now(), Confirmed: picked,
			RenewSite: s.primeSite()}
		if !prime.SignedIn(cookies) {
			http.Error(w, "not signed in to Prime Video yet", http.StatusBadRequest)
			return
		}
		if err := saved.Save(prime.SessionPath(s.DataDir)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.primeKick()
		names := []string{}
		for site := range sites {
			names = append(names, site)
		}
		s.Log.Info("Prime Video connected from a phone", "phone", dev, "amazon_sites", names)
		writeJSONResp(w, map[string]bool{"saved": true})
	}))
	// whether Netflix and Prime Video are connected, for the phone's
	// buttons, as the dashboard shows them: Netflix's profile as Netflix
	// says it; Prime's profile read and whether you confirmed it
	mux.HandleFunc("GET "+appStatusPath, phone(func(w http.ResponseWriter, r *http.Request, _ string) {
		type state struct {
			Connected bool     `json:"connected"`
			Profile   string   `json:"profile,omitempty"`
			Profiles  []string `json:"profiles,omitempty"`
			Confirmed bool     `json:"confirmed,omitempty"`
			Error     string   `json:"error,omitempty"`
			// Site: the Amazon site that renews the session, which the
			// phone's sign-in also covers (prime.Saved.RenewSite)
			Site string `json:"site,omitempty"`
		}
		nf := s.NetflixStatus(r.Context())
		out := map[string]state{"netflix": {Connected: nf.Profile != "", Profile: nf.Profile, Error: nf.Error}}
		// as the dashboard: what was last read, and if nothing was read
		// since connecting, one read paced like every other (it waits after
		// a refusal and never asks right after another request)
		ps := s.PrimeStatus(r.Context())
		who := ps.Reading
		if who == "" {
			who = ps.Profile
		}
		// refused for now is still connected: signing in again does not help
		out["prime"] = state{Connected: ps.Saved && (ps.Error == "" || s.primeRefused()), Profile: who, Profiles: ps.Profiles,
			Confirmed: ps.Confirmed || len(ps.Profiles) == 1, Error: ps.Error, Site: s.primeSite()}
		writeJSONResp(w, out)
	}))
	// the dashboard, inside the app: a cookie that lets it in, as a phone
	// allowed in from Remote access gets (the app sets it in its web view)
	mux.HandleFunc("POST "+appDashPath, phone(func(w http.ResponseWriter, r *http.Request, dev string) {
		s.mu.Lock()
		rm := s.remote
		s.mu.Unlock()
		if rm == nil {
			http.Error(w, "the server is not running", http.StatusServiceUnavailable)
			return
		}
		out := map[string]string{"cookie": remoteCookie, "value": rm.admitApp(dev)}
		if rm.awaySite != nil {
			if u := rm.awaySite(r.Context()); u != "" {
				out["away"] = u // where to open it away from home
			}
		}
		writeJSONResp(w, out)
	}))
	// "Yes, that's mine": the Prime profile read is the one you use
	mux.HandleFunc("POST "+appConfirmPath, phone(func(w http.ResponseWriter, r *http.Request, _ string) {
		if err := s.ConfirmPrimeProfile(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSONResp(w, map[string]bool{"confirmed": true})
	}))
	mux.HandleFunc("GET "+appAlertsPath, phone(func(w http.ResponseWriter, r *http.Request, _ string) {
		type ask struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind,omitempty"`
			Code string `json:"code"`
		}
		asks := []ask{}
		s.mu.Lock()
		rm := s.remote
		s.mu.Unlock()
		if rm != nil {
			for _, p := range rm.snapshot(r).Pending {
				asks = append(asks, ask{p.ID, p.Name, p.Kind, p.Code})
			}
		}
		out := map[string]any{"asks": asks}
		if rm != nil && rm.phoneRelay != nil {
			// always said, "" too: unlinked from misala.tv, the phone forgets it
			out["relay"] = rm.phoneRelay(r.Context())
		}
		writeJSONResp(w, out)
	}))
}

// primeSite is the Amazon site that renews your Prime Video session: the
// one a renewal went to, else your country's.
func (s *Server) primeSite() string {
	if sv, err := prime.LoadSaved(prime.SessionPath(s.DataDir)); err == nil && sv.RenewSite != "" {
		return sv.RenewSite
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return prime.HomeSite(s.Config.Country())
}

// readCookies reads {"cookies": {name: value}, "picked": bool, "sites": …} from a
// phone; picked says you chose the profile on the phone.
// sites: the cookies of the sites the sign-in went through, by host
// ({"www.amazon.com.mx": {name: value}}), for Prime (see amazonSites).
type phoneCookies struct {
	Cookies map[string]string            `json:"cookies"`
	Picked  bool                         `json:"picked"`
	Sites   map[string]map[string]string `json:"sites"`
}

func readCookies(w http.ResponseWriter, r *http.Request) (phoneCookies, bool) {
	var req phoneCookies
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil || len(req.Cookies) == 0 || len(req.Cookies) > 200 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return req, false
	}
	return req, true
}

// amazonSites keeps the Amazon sites among the ones the phone's sign-in
// went through, by domain: Prime renews its tokens there (prime.Saved).
func amazonSites(in map[string]map[string]string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for host, cs := range in {
		if site := prime.AmazonSite(host); site != "" && len(cs) > 0 && len(cs) <= 200 && len(out) < 5 {
			out[site] = cs
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
