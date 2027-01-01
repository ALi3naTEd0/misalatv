package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Remote access opens the dashboard to your home network (a phone, a
// tablet, another computer), with nothing else to install. The dashboard
// has no password, so each new phone or tablet is approved once, like a TV:
// it shows a code, and you allow it from this computer (or from a device
// already allowed). It then keeps a cookie that lets it in. This computer
// itself never needs one.

const (
	remoteCookie   = "misalatv_device"
	remoteSetting  = "remote"         // "on" = open to the network
	devicesSetting = "remote:devices" // the allowed ones, as JSON
	pairTTL        = 10 * time.Minute
	maxPending     = 5
	maxPendingFrom = 2 // from one address (the relay counts as one)
)

// RemoteDevice is a phone, tablet or computer allowed in.
type RemoteDevice struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Hash  string    `json:"hash,omitempty"` // of its cookie; never sent out
	Added time.Time `json:"added"`
	Seen  time.Time `json:"seen,omitzero"`
	// App is the phone app device this way in belongs to: the app opens
	// the dashboard inside it with this cookie (one per phone)
	App string `json:"app,omitempty"`
}

// PairRequest is a device asking to come in, waiting for you.
type PairRequest struct {
	ID   string    `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
	IP   string    `json:"ip"`
	At   time.Time `json:"at"`
	// Kind is "tv" for MiSalaTV's app on a TV, "phone" for it on a phone, "browser" for the extension in a browser of another computer
	// asking to report what it plays (it gets a browser token, not a way in
	// to the dashboard); empty for a device asking to open the dashboard.
	Kind string `json:"kind,omitempty"`
	// Typed: the device shows a code of its own that it never sends; you
	// type it here, and the device checks this MiSalaTV got it (proof in
	// pairStatus), so a look-alike on the network cannot pass for it
	Typed  bool   `json:"typed,omitempty"`
	secret string // the code you typed for a Typed request
	state  string // waiting | allowed | refused
	token  string // the cookie (or, for a browser, the token) it gets once allowed
	again  string // a browser: the device it was linked as before; a phone: its install ID
	from   string // the address that asked (queueFullLocked)
	dev    string // a browser: the device it was linked as
}

// RemoteState is what Settings shows.
type RemoteState struct {
	On bool `json:"on"`
	// Fixed: the settings file already serves the dashboard on the network
	// (listen = "0.0.0.0:…"), so the switch cannot close it.
	Fixed   bool           `json:"fixed,omitempty"`
	URLs    []string       `json:"urls"` // where to open it from a phone
	Pending []PairRequest  `json:"pending"`
	Devices []RemoteDevice `json:"devices"`
	Here    bool           `json:"here"` // this request comes from this computer
	// BrowserRelay is the address a browser away from home links with
	// (misala.tv), when this MiSalaTV is linked to it
	BrowserRelay string `json:"browser_relay,omitempty"`
	Error        string `json:"error,omitempty"`
}

type remote struct {
	// localKey, when set (inside the TV app), is what a caller on this
	// machine must send (X-MiSalaTV-Local) to count as the owner: other
	// apps on the TV reach 127.0.0.1 too
	localKey string
	// certFP is the dashboard certificate's SHA-256 (tlsdash.go): the
	// apps learn it with their token and accept no other
	certFP  string
	st      *store.Store
	mu      sync.Mutex
	on      bool
	fixed   bool
	port    string
	pending map[string]*PairRequest
	devices []RemoteDevice
	saved   time.Time        // when Seen times were last saved
	rebind  func(bool) error // opens or closes the listener to the network
	// linkBrowser adds a browser that asked from another computer and
	// returns its token (Server.LinkOtherBrowser)
	linkBrowser func(ctx context.Context, name, again string) (string, string, error)
	browserOf   func(token string) string // the browser device a token is, or ""
	// linkTV links MiSalaTV's app on a TV that asked with its code, from ip:
	// the token it reports with and the device it reports as.
	linkTV func(ctx context.Context, name, ip string) (string, string, error)
	// expected: boxes MiSalaTV just installed its TV app on, over ADB (it
	// trusts them already), by address: their app's pairing needs no code.
	expected map[string]expectedTV
	// linkPhone links MiSalaTV's app on a phone, known by its install ID.
	linkPhone func(ctx context.Context, name, install string) (string, string, error)
	// tvReads says the request comes from a linked TV app reading what its
	// screen shows (tvReadable): with its token, nothing else.
	tvReads func(r *http.Request) bool
	// browserRelay is where a browser reaches this MiSalaTV away from home
	// (misala.tv), or "": a linked browser keeps it for when home's address
	// does not answer
	browserRelay func(ctx context.Context) string
	// phoneRelay is where the phone app's widget reads away from home
	// (phoneaway.go), or ""
	phoneRelay func(ctx context.Context) string
	// awaySite is misala.tv's page that opens this MiSalaTV away from home
	// (for the phone app, when home does not answer), or "" if not linked
	awaySite func(ctx context.Context) string
	// forgetApp ends the link of a phone app whose dashboard entry you
	// removed: without it the app's token would let it straight back in
	forgetApp func(ctx context.Context, device string)
	// logKey lets one device in without anybody approving it (logkey.go)
	logKey   string
	keySince time.Time // the minute the wrong ones are counted in
	keyWrong int
}

func newRemote(ctx context.Context, st *store.Store, addr string) *remote {
	rm := &remote{st: st, pending: map[string]*PairRequest{}}
	host, port, _ := net.SplitHostPort(addr)
	rm.port = port
	rm.fixed = !isLoopbackHost(host)
	if v, _ := st.Setting(ctx, store.LocalUserID, remoteSetting, ""); v == "on" {
		rm.on = true
	}
	if v, _ := st.Setting(ctx, store.LocalUserID, devicesSetting, ""); v != "" {
		_ = json.Unmarshal([]byte(v), &rm.devices)
	}
	return rm
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// local says the request comes from this computer.
func local(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// hostPart is the address without its port.
func hostPart(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func randomID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// owner says the request comes from this machine's owner: from loopback,
// and with the local key when there is one.
func (rm *remote) owner(r *http.Request) bool {
	if !local(r) {
		return false
	}
	if foreign, _ := r.Context().Value(otherUserKey{}).(bool); foreign {
		return false // another account on this computer: not the owner
	}
	return rm.localKey == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-MiSalaTV-Local")), []byte(rm.localKey)) == 1
}

// allowed says the request may use the dashboard: from this computer, or
// from a device allowed in.
func (rm *remote) allowed(r *http.Request) bool {
	if rm.owner(r) {
		return true
	}
	c, err := r.Cookie(remoteCookie)
	if err != nil || c.Value == "" {
		return false
	}
	h := hashToken(c.Value)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !rm.on && !rm.fixed && net.ParseIP(hostPart(r.RemoteAddr)) != nil {
		// remote access is off: no device on the network comes in, not even
		// over a connection it opened before (misala.tv has its own switch)
		return false
	}
	for i := range rm.devices {
		if rm.devices[i].Hash == h {
			now := time.Now()
			rm.devices[i].Seen = now
			if now.Sub(rm.saved) > time.Hour {
				rm.saveLocked()
			}
			return true
		}
	}
	return false
}

func (rm *remote) saveLocked() {
	rm.saved = time.Now()
	b, _ := json.Marshal(rm.devices)
	_ = rm.st.SetSetting(context.Background(), store.LocalUserID, devicesSetting, string(b))
}

// gate keeps devices not allowed in to the page itself and to asking to
// come in: the page has to load to show them the code.
func (rm *remote) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") || p == "/api/v1/pair" || p == browserEventsPath || p == browserPairPath || strings.HasPrefix(p, browserPairPath+"/") || p == tvReportPath || p == tvCertPath || p == tvPairPath || strings.HasPrefix(p, tvPairPath+"/") || strings.HasPrefix(p, "/api/v1/pair/") || rm.allowed(r) || (rm.tvReads != nil && rm.tvReads(r)) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("X-MiSalaTV-Pair", "1")
		http.Error(w, "this device is not allowed in yet: approve it on the computer running misala.tv", http.StatusUnauthorized)
	})
}

func (rm *remote) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/pair", rm.askPair)
	mux.HandleFunc("GET /api/v1/pair/{id}", rm.pairStatus)
	mux.HandleFunc("POST /api/v1/pair/{id}/key", rm.useKey)
	mux.HandleFunc("POST "+browserPairPath, rm.askBrowser)
	mux.HandleFunc("GET "+browserPairPath+"/{id}", rm.pairStatus)
	mux.HandleFunc("POST "+tvPairPath, rm.askTV)
	mux.HandleFunc("GET "+tvPairPath+"/{id}", rm.pairStatus)
	mux.HandleFunc("GET /api/v1/remote", rm.state)
	mux.HandleFunc("PUT /api/v1/remote", rm.setOn)
	mux.HandleFunc("POST /api/v1/remote/pending/{id}", rm.answer)
	mux.HandleFunc("DELETE /api/v1/remote/devices/{id}", rm.forget)
}

// queueFullLocked: the waiting list is full, or this address already has
// its share of it (one device on the network cannot fill it for others).
// A request you answered no longer takes a place, even if its device never
// comes back to ask how it went.
func (rm *remote) queueFullLocked(r *http.Request) bool {
	from, all, here := hostPart(r.RemoteAddr), 0, 0
	for _, p := range rm.pending {
		if p.state != "waiting" {
			continue
		}
		all++
		if p.from == from {
			here++
		}
	}
	return all >= maxPending || here >= maxPendingFrom
}

func (rm *remote) expireLocked() {
	for id, p := range rm.pending {
		if time.Since(p.At) > pairTTL {
			delete(rm.pending, id)
		}
	}
}

// askPair: a device not allowed in asks to come in, and gets its code.
func (rm *remote) askPair(w http.ResponseWriter, r *http.Request) {
	if rm.allowed(r) {
		writeJSONResp(w, map[string]string{"state": "allowed"})
		return
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	if rm.queueFullLocked(r) {
		http.Error(w, "too many devices waiting; try again in a few minutes", http.StatusTooManyRequests)
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(10000))
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	p := &PairRequest{ID: randomID(12), Code: fmt.Sprintf("%04d", n.Int64()), Name: deviceName(r.UserAgent()), IP: ip, At: time.Now(), state: "waiting", from: hostPart(r.RemoteAddr)}
	rm.pending[p.ID] = p
	writeJSONResp(w, map[string]any{"id": p.ID, "code": p.Code, "state": "waiting", "key": rm.takesKeyLocked(r)})
}

// askBrowser: the extension in a browser of another computer asks to
// report what it plays here. Like a phone asking to come in, it shows a
// code and waits for you to allow it; it then gets a browser token, which
// lets it report and nothing else.
func (rm *remote) askBrowser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`  // the browser's family: Chromium or Firefox
		Again string `json:"again"` // the device it was linked as before, if any
		Token string `json:"token"` // and the token it had: proof it was that device
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req)
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 30 || strings.ContainsAny(name, "<>\"\n\r") {
		name = "Browser"
	}
	// linked again as the same device only with that device's token: a
	// name alone would let anyone take a linked browser's place
	again := strings.TrimSpace(req.Again)
	if again != "" && (req.Token == "" || rm.browserOf == nil || !strings.EqualFold(rm.browserOf(req.Token), again)) {
		again = ""
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	if rm.queueFullLocked(r) {
		http.Error(w, "too many devices waiting; try again in a few minutes", http.StatusTooManyRequests)
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(10000))
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if r.RemoteAddr == "relay-browser" {
		ip = "away, through misala.tv"
	}
	p := &PairRequest{ID: randomID(12), Code: fmt.Sprintf("%04d", n.Int64()), Name: name, IP: ip, At: time.Now(), Kind: "browser", state: "waiting", again: again, from: hostPart(r.RemoteAddr)}
	rm.pending[p.ID] = p
	writeJSONResp(w, map[string]string{"id": p.ID, "code": p.Code, "state": "waiting"})
}

// askTV: MiSalaTV's app on a TV asks to send what plays on it here. It
// shows a code and waits for you to allow it, like the extension.
type expectedTV struct {
	at   time.Time
	code func(ctx context.Context, id string) string // reads the app's code over ADB
}

// expectTV: MiSalaTV just installed its app on the box at host, and can
// read the code it shows with code.
func (rm *remote) expectTV(host string, code func(ctx context.Context, id string) string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if rm.expected == nil {
		rm.expected = map[string]expectedTV{}
	}
	rm.expected[host] = expectedTV{time.Now(), code}
}

// expectedTV is how to read the code of the app asking from ip, when it is
// one MiSalaTV installed in the last 30 minutes (once), else nil.
func (rm *remote) expectedTVLocked(ip string) func(ctx context.Context, id string) string {
	e, ok := rm.expected[ip]
	delete(rm.expected, ip)
	if !ok || time.Since(e.at) > 30*time.Minute {
		return nil
	}
	return e.code
}

var typedCodeRe = regexp.MustCompile(`^[0-9]{6}$`)

// pairProof is what shows the device that the MiSalaTV it links to got the
// code it showed you: only that code makes it.
// It covers the certificate too, so nobody can swap theirs in on the way.
func pairProof(secret, id, token, cert string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("misalatv-pair:" + id + ":" + token + ":" + cert))
	return hex.EncodeToString(m.Sum(nil))
}

func (rm *remote) askTV(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`    // the TV's (or phone's) model
		Kind    string `json:"kind"`    // "phone" for the phone app; "" = a TV
		Install string `json:"install"` // the phone app's install ID
		// Proof: the app shows its own code, to be typed here (Typed)
		Proof bool `json:"proof"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req)
	name := strings.TrimSpace(req.Name)
	kind := "tv"
	if req.Kind == "phone" {
		kind = "phone"
	}
	if name == "" || len([]rune(name)) > 40 || strings.ContainsAny(name, "<>\"\n") {
		name = map[string]string{"tv": "TV", "phone": "Phone"}[kind]
	}
	rm.mu.Lock()
	rm.expireLocked()
	if rm.queueFullLocked(r) {
		rm.mu.Unlock()
		http.Error(w, "too many devices waiting; try again in a few minutes", http.StatusTooManyRequests)
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(10000))
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	p := &PairRequest{ID: randomID(12), Code: fmt.Sprintf("%04d", n.Int64()), Name: name, IP: ip, At: time.Now(), Kind: kind, state: "waiting", again: strings.TrimSpace(req.Install), from: hostPart(r.RemoteAddr)}
	if req.Proof {
		p.Code, p.Typed = "", true
	}
	rm.pending[p.ID] = p
	var code func(context.Context, string) string
	if kind == "tv" && p.Typed && rm.linkTV != nil {
		code = rm.expectedTVLocked(ip)
	}
	link := rm.linkTV
	rm.mu.Unlock()
	if code != nil {
		// MiSalaTV put this app on the box itself: no code to type, it
		// reads the one the app shows over ADB (the app waits a moment
		// for it to be there)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		go func() {
			defer cancel()
			var secret string
			for i := 0; i < 5 && secret == ""; i++ {
				time.Sleep(2 * time.Second)
				secret = code(ctx, p.ID)
			}
			if !typedCodeRe.MatchString(secret) {
				return // you type it, as for any other TV
			}
			if tok, dev, err := link(ctx, name, ip); err == nil {
				rm.mu.Lock()
				if p.state == "waiting" {
					p.state, p.token, p.dev, p.secret = "allowed", tok, dev, secret
				}
				rm.mu.Unlock()
			}
		}()
	}
	out := map[string]string{"id": p.ID, "state": "waiting"}
	if !p.Typed {
		out["code"] = p.Code
	}
	writeJSONResp(w, out)
}

// pairStatus: the waiting device asks how it went; once allowed, it gets
// its cookie here.
func (rm *remote) pairStatus(w http.ResponseWriter, r *http.Request) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	p := rm.pending[r.PathValue("id")]
	if p == nil {
		writeJSONResp(w, map[string]string{"state": "expired"})
		return
	}
	if p.Kind == "browser" || p.Kind == "tv" || p.Kind == "phone" {
		if p.state != "waiting" {
			delete(rm.pending, p.ID)
		}
		out := map[string]string{"state": p.state}
		if p.state == "allowed" {
			out["token"], out["device"] = p.token, p.dev
			if rm.certFP != "" {
				out["cert"] = rm.certFP // what the app accepts from now on (HTTPS)
			}
			if p.Typed {
				out["proof"] = pairProof(p.secret, p.ID, p.token, rm.certFP)
			}
			if rm.browserRelay != nil {
				if u := rm.browserRelay(r.Context()); u != "" {
					out["relay"] = u
				}
			}
		}
		writeJSONResp(w, out)
		return
	}
	if p.state == "allowed" {
		http.SetCookie(w, &http.Cookie{Name: remoteCookie, Value: p.token, Path: "/", MaxAge: 10 * 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		delete(rm.pending, p.ID)
	} else if p.state == "refused" {
		delete(rm.pending, p.ID)
	}
	writeJSONResp(w, map[string]string{"state": p.state})
}

func (rm *remote) snapshot(r *http.Request) RemoteState {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	s := RemoteState{On: rm.on || rm.fixed, Fixed: rm.fixed, Here: rm.owner(r), Pending: []PairRequest{}, Devices: []RemoteDevice{}}
	for _, p := range rm.pending {
		if p.state == "waiting" {
			s.Pending = append(s.Pending, *p)
		}
	}
	slices.SortFunc(s.Pending, func(a, b PairRequest) int { return a.At.Compare(b.At) })
	for _, d := range rm.devices {
		d.Hash = ""
		s.Devices = append(s.Devices, d)
	}
	if rm.browserRelay != nil {
		s.BrowserRelay = rm.browserRelay(r.Context())
	}
	if s.On {
		for _, ip := range lanIPs() {
			s.URLs = append(s.URLs, "http://"+net.JoinHostPort(ip, rm.port)+"/")
		}
	}
	return s
}

// waiting are the devices asking to come in now.
func (rm *remote) waiting() []PairRequest {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	var out []PairRequest
	for _, p := range rm.pending {
		if p.state == "waiting" {
			out = append(out, *p)
		}
	}
	return out
}

// Waiting is how many devices are asking to come in (the dashboard shows it
// anywhere, so you can let them in).
func (rm *remote) Waiting() int {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.expireLocked()
	n := 0
	for _, p := range rm.pending {
		if p.state == "waiting" {
			n++
		}
	}
	return n
}

func (rm *remote) state(w http.ResponseWriter, r *http.Request) {
	writeJSONResp(w, rm.snapshot(r))
}

func (rm *remote) setOn(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.On && !rm.owner(r) {
		// as the switch in Settings says: another device can only turn it off
		http.Error(w, "turn on Remote access from the computer running misala.tv", http.StatusForbidden)
		return
	}
	rm.mu.Lock()
	fixed, rebind := rm.fixed, rm.rebind
	rm.mu.Unlock()
	var err error
	if !fixed && rebind != nil {
		err = rebind(req.On)
	}
	if err == nil {
		rm.mu.Lock()
		rm.on = req.On
		if !req.On {
			clear(rm.pending)
		}
		rm.mu.Unlock()
		v := ""
		if req.On {
			v = "on"
		}
		err = rm.st.SetSetting(r.Context(), store.LocalUserID, remoteSetting, v)
	}
	s := rm.snapshot(r)
	if err != nil {
		s.Error = err.Error()
	}
	writeJSONResp(w, s)
}

// answer allows or refuses a device waiting to come in.
func (rm *remote) answer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Allow bool   `json:"allow"`
		Code  string `json:"code"` // for a Typed request: the code the device shows
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	req.Code = strings.ReplaceAll(strings.TrimSpace(req.Code), " ", "")
	rm.mu.Lock()
	p := rm.pending[r.PathValue("id")]
	if p != nil && p.Typed && req.Allow && !typedCodeRe.MatchString(req.Code) {
		rm.mu.Unlock()
		http.Error(w, "type the 6-digit code the device shows", http.StatusBadRequest)
		return
	}
	if p != nil && p.state == "waiting" && (p.Kind == "tv" || p.Kind == "phone") && req.Allow {
		name, ip, link := p.Name, p.IP, rm.linkTV
		if p.Kind == "phone" {
			ip, link = p.again, rm.linkPhone
		}
		rm.mu.Unlock()
		if link == nil {
			http.Error(w, "the server is not running", http.StatusServiceUnavailable)
			return
		}
		tok, dev, err := link(r.Context(), name, ip)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rm.mu.Lock()
		if p.state == "waiting" {
			p.state, p.token, p.dev, p.secret = "allowed", tok, dev, req.Code
		}
		rm.mu.Unlock()
		writeJSONResp(w, rm.snapshot(r))
		return
	}
	if p != nil && p.state == "waiting" && p.Kind == "browser" && req.Allow {
		name, again, link := p.Name, p.again, rm.linkBrowser
		rm.mu.Unlock()
		if link == nil {
			http.Error(w, "the server is not running", http.StatusServiceUnavailable)
			return
		}
		tok, dev, err := link(r.Context(), name, again)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rm.mu.Lock()
		if p.state == "waiting" {
			p.state, p.token, p.dev = "allowed", tok, dev
		}
		rm.mu.Unlock()
		writeJSONResp(w, rm.snapshot(r))
		return
	}
	if p != nil && p.state == "waiting" {
		if req.Allow {
			rm.admitLocked(p)
		} else {
			p.state = "refused"
		}
	}
	rm.mu.Unlock()
	if p == nil {
		http.Error(w, "that request is gone; ask again from the device", http.StatusNotFound)
		return
	}
	writeJSONResp(w, rm.snapshot(r))
}

// admitLocked lets a waiting device open the dashboard.
func (rm *remote) admitLocked(p *PairRequest) {
	p.state, p.token = "allowed", randomID(32)
	rm.devices = append(rm.devices, RemoteDevice{ID: randomID(6), Name: p.Name, Hash: hashToken(p.token), Added: time.Now()})
	rm.saveLocked()
}

// admitApp lets the phone app linked as device open the dashboard: the
// cookie value for it, replacing the one it had. The phone was allowed in
// once, with its code, so it needs no second one.
func (rm *remote) admitApp(device string) string {
	tok := randomID(32)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.devices = slices.DeleteFunc(rm.devices, func(d RemoteDevice) bool { return d.App == device })
	rm.devices = append(rm.devices, RemoteDevice{ID: randomID(6), Name: device + " · app", Hash: hashToken(tok), Added: time.Now(), App: device})
	rm.saveLocked()
	return tok
}

// forget takes a device's permission away.
func (rm *remote) forget(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var apps []string
	rm.mu.Lock()
	rm.devices = slices.DeleteFunc(rm.devices, func(d RemoteDevice) bool {
		if d.ID == id && d.App != "" {
			apps = append(apps, d.App)
		}
		return d.ID == id
	})
	rm.saveLocked()
	forget := rm.forgetApp
	rm.mu.Unlock()
	if forget != nil {
		for _, a := range apps {
			forget(r.Context(), a)
		}
	}
	writeJSONResp(w, rm.snapshot(r))
}

func writeJSONResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// deviceName is a plain name for a browser, from what it says it is.
func deviceName(ua string) string {
	kind := "Device"
	for _, k := range []struct{ in, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "Chromebook"},
		{"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, k.in) {
			kind = k.name
			break
		}
	}
	browser := ""
	for _, b := range []struct{ in, name string }{
		{"Edg/", "Edge"}, {"Firefox/", "Firefox"}, {"SamsungBrowser/", "Samsung Internet"},
		{"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	} {
		if strings.Contains(ua, b.in) {
			browser = b.name
			break
		}
	}
	if browser == "" {
		return kind
	}
	return kind + " · " + browser
}

// lanIPs are this computer's addresses on the home network, the ones a
// phone on the same Wi-Fi reaches: private IPv4, without VPNs, Tailscale
// or containers.
func lanIPs() []string {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	skip := []string{"lo", "tailscale", "nordlynx", "tun", "tap", "wg", "docker", "podman", "br-", "veth", "virbr", "cni", "utun", "vmnet", "vboxnet"}
	var out []string
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || slices.ContainsFunc(skip, func(p string) bool { return strings.HasPrefix(ifc.Name, p) }) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			out = append(out, n.IP.String())
		}
	}
	// 192.168.x first: what home routers hand out
	slices.SortStableFunc(out, func(a, b string) int {
		return boolInt(!strings.HasPrefix(a, "192.168.")) - boolInt(!strings.HasPrefix(b, "192.168."))
	})
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// dashListener serves the dashboard on its address, and on every network
// address of the same port while remote access is on.
type dashListener struct {
	mu   sync.Mutex
	hs   *http.Server
	base string // the settings' address, 127.0.0.1:7791
	ln   net.Listener
	wide bool // on every network address now
	wg   *sync.WaitGroup
	tls  *tls.Config // HTTPS beside HTTP (tlsdash.go)
	log  func(msg string, args ...any)
}

func (d *dashListener) serve(ln net.Listener) {
	d.ln = ln
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		if err := d.hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			d.log("dashboard stopped", "err", err)
		}
	}()
}

func (d *dashListener) listen(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil || d.tls == nil {
		return ln, err
	}
	return bothListener{ln, d.tls}, nil
}

// open moves the dashboard to all addresses (on) or back to the settings'
// one; the page asking keeps its connection meanwhile.
func (d *dashListener) open(on bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, port, _ := net.SplitHostPort(d.base)
	want := d.base
	if on {
		want = net.JoinHostPort("", port)
	}
	if d.ln != nil && d.wide == on {
		return nil
	}
	old := ""
	if d.ln != nil {
		old = d.ln.Addr().String()
		d.ln.Close()
	}
	ln, err := d.listen(want)
	if err != nil {
		if old != "" {
			if back, err2 := d.listen(old); err2 == nil {
				d.serve(back)
			}
		}
		return fmt.Errorf("could not open port %s to the network: %w", port, err)
	}
	d.serve(ln)
	d.wide = on
	d.log("dashboard", "url", "http://"+ln.Addr().String()+"/", "network", on)
	return nil
}

// otherUserKey marks, in a connection's context, that another user of this
// computer opened it (peer_linux.go): 127.0.0.1 is shared by every account.
type otherUserKey struct{}

// markOtherUser is the server's ConnContext: it looks up once per
// connection who opened a loopback one.
func markOtherUser(ctx context.Context, c net.Conn) context.Context {
	if a, ok := c.RemoteAddr().(*net.TCPAddr); ok && a.IP.IsLoopback() && otherUser(c.LocalAddr(), c.RemoteAddr()) {
		return context.WithValue(ctx, otherUserKey{}, true)
	}
	return ctx
}
