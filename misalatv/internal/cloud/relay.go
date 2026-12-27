package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// relayed is one dashboard request that came through misala.tv, and its answer.
type relayed struct {
	ID      string            `json:"id"`
	Method  string            `json:"method,omitempty"`
	Path    string            `json:"path,omitempty"`
	Status  int               `json:"status,omitempty"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`           // base64url
	More    bool              `json:"more,omitempty"` // a big answer: more pieces follow
}

// answerPiece is how much of an answer's body goes in one message: misala.tv
// takes WebSocket messages of a limited size, so a big answer (an export)
// goes in pieces.
const answerPiece = 1 << 20

// Relay keeps this MiSalaTV reachable from misala.tv while it is linked:
// an outgoing WebSocket (no port to open), opened again whenever it drops,
// and every request on it answered by h, the dashboard and its API.
func (l *Link) Relay(ctx context.Context, h http.Handler) {
	wait := 2 * time.Second
	for ctx.Err() == nil {
		if l.Settings.Get(ctx, keyConnector) == "" {
			wait = 2 * time.Second
			sleep(ctx, 10*time.Second) // not linked: look again soon
			continue
		}
		start := time.Now()
		err := l.relayOnce(ctx, h)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			wait = 100 * time.Millisecond // it was up a while: a blip, not a refusal
		}
		l.log().Info("misala.tv relay closed; opening it again", "err", err, "in", wait)
		sleep(ctx, wait)
		wait = min(max(wait*2, 2*time.Second), 2*time.Minute)
	}
}

// The connection is asked whether it lives every relayPing. An answer that
// does not come within relayAgain is asked for again, and after relayMissed
// more without one the connection is taken for dead: some 20 seconds after
// it died, 35 at most.
const (
	relayPing   = 15 * time.Second
	relayAgain  = 5 * time.Second
	relayMissed = 3
)

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (l *Link) relayURL(ctx context.Context) (string, error) {
	id := l.Settings.Get(ctx, keyConnector)
	priv, err := l.key()
	if err != nil {
		return "", err
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sig := ed25519.Sign(priv, []byte("misalatv:relay:"+id+":"+ts))
	u := strings.Replace(l.base(), "https://", "wss://", 1)
	u = strings.Replace(u, "http://", "ws://", 1)
	return u + "/connector/relay?" + url.Values{"id": {id}, "ts": {ts}, "sig": {b64.EncodeToString(sig)}}.Encode(), nil
}

func (l *Link) relayOnce(ctx context.Context, h http.Handler) error {
	u, err := l.relayURL(ctx)
	if err != nil {
		return err
	}
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	c, _, err := websocket.Dial(dctx, u, &websocket.DialOptions{HTTPHeader: http.Header{"User-Agent": {"MiSalaTV/" + l.Version}}})
	cancel()
	if err != nil {
		return err
	}
	defer c.CloseNow()
	c.SetReadLimit(16 << 20)
	l.log().Info("misala.tv relay open")
	l.setRelay(true)
	defer l.setRelay(false)

	rctx, stop := context.WithCancel(ctx)
	defer stop()
	// unlinking closes this connection at once (forget)
	l.mu.Lock()
	l.cutRelay = stop
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.cutRelay = nil
		l.mu.Unlock()
	}()
	// an unlink that came while this was opening: forget deletes the link
	// before it looks for cutRelay, so one of the two always sees the other
	if l.Settings.Get(rctx, keyConnector) == "" {
		return errors.New("unlinked")
	}
	var wmu sync.Mutex
	write := func(b []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		wctx, cancel := context.WithTimeout(rctx, 30*time.Second)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, b)
	}
	// keep-alive: misala.tv answers "pong" without waking up; a connection
	// that stops answering (misala.tv restarted, a sleeping router) is
	// closed and opened again before the dashboard says it can't reach
	// MiSalaTV. One late or lost pong is not enough: closing then cut the
	// dashboard off every few minutes.
	every, again := relayPing, relayAgain
	if l.pingEvery > 0 {
		every, again = l.pingEvery, l.pingEvery
	}
	alive := make(chan struct{}, 1)
	go func() {
		t := time.NewTimer(every)
		defer t.Stop()
		asked := 0
		for {
			select {
			case <-rctx.Done():
				return
			case <-alive:
				if asked > 0 {
					asked = 0
					t.Reset(every)
				}
			case <-t.C:
				if asked > relayMissed || write([]byte("ping")) != nil {
					c.CloseNow()
					return
				}
				asked++
				t.Reset(again)
			}
		}
	}()
	for {
		_, msg, err := c.Read(rctx)
		if err != nil {
			return err
		}
		select {
		case alive <- struct{}{}:
		default:
		}
		if string(msg) == "pong" {
			continue
		}
		var in relayed
		if json.Unmarshal(msg, &in) != nil || in.ID == "" {
			continue
		}
		go func() {
			out := serveRelayed(rctx, h, in, l.passKey(rctx), l.Settings.Get(rctx, keyConnector))
			for _, piece := range pieces(out) {
				b, _ := json.Marshal(piece)
				if err := write(b); err != nil {
					l.log().Debug("misala.tv relay answer", "err", err)
					return
				}
			}
		}()
	}
}

// BrowserPath says a request is one of the extension's own calls: report,
// ask for a code, ask how it went.
func BrowserPath(method, path string) bool {
	switch {
	case method == http.MethodPost && (path == "/api/v1/browser/events" || path == "/api/v1/browser/pair"):
		return true
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/browser/pair/"):
		id := strings.TrimPrefix(path, "/api/v1/browser/pair/")
		return id != "" && !strings.ContainsAny(id, "/?#")
	}
	return false
}

// PhonePath says a request is one the phone app's widget may read away from
// home: what plays, and Up next.
func PhonePath(method, path string) bool {
	return method == http.MethodGet && (path == "/api/v1/now" || path == "/api/v1/upnext")
}

// pieces splits an answer whose body is too big for one message: the first
// piece carries status and headers, and all but the last say more.
func pieces(a relayed) []relayed {
	body, _ := b64.DecodeString(a.Body)
	if len(body) <= answerPiece {
		return []relayed{a}
	}
	var out []relayed
	for at := 0; at < len(body); at += answerPiece {
		p := relayed{ID: a.ID, Headers: map[string]string{}, Body: b64.EncodeToString(body[at:min(at+answerPiece, len(body))]), More: at+answerPiece < len(body)}
		if at == 0 {
			p.Status, p.Headers = a.Status, a.Headers
		}
		out = append(out, p)
	}
	return out
}

// publicFiles are what browsers fetch without cookies to install the app
// (misala.tv lets them through without a pass): they say nothing about you.
var publicFiles = map[string]bool{"/manifest.json": true, "/favicon.svg": true, "/icon-192.png": true, "/icon-512.png": true, "/icon-maskable.png": true, "/apple-touch-icon.png": true}

// passSkew is how far misala.tv's clock may be from this computer's.
const passSkew = 2 * time.Minute

// usedPasses remembers the nonces of the passes already taken, until they
// expire, so a pass works once.
type usedPasses struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// take records nonce n until its pass expires; false if it was taken before.
func (u *usedPasses) take(n string, until time.Time) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	if u.seen == nil {
		u.seen = map[string]time.Time{}
	}
	for k, t := range u.seen {
		if now.After(t) {
			delete(u.seen, k)
		}
	}
	if _, ok := u.seen[n]; ok {
		return false
	}
	u.seen[n] = until
	return true
}

var passesTaken usedPasses

// validPass says a relayed request carries a pass misala.tv signed after
// checking your account: for this MiSalaTV, this method, path and body,
// still fresh and not used before. The relay in between cannot make one
// up, change the body or play one again.
func validPass(pass string, key ed25519.PublicKey, connector, method, path string, body []byte) bool {
	payload, sig, ok := strings.Cut(pass, ".")
	if !ok {
		return false
	}
	s, err := b64.DecodeString(sig)
	if err != nil || !ed25519.Verify(key, []byte(payload), s) {
		return false
	}
	raw, err := b64.DecodeString(payload)
	if err != nil {
		return false
	}
	var p struct {
		C   string `json:"c"`
		M   string `json:"m"`
		P   string `json:"p"`
		B   string `json:"b"`
		N   string `json:"n"`
		Exp int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return false
	}
	exp := time.UnixMilli(p.Exp)
	now := time.Now()
	sum := sha256.Sum256(body)
	if p.C != connector || connector == "" || p.M != method || p.P != path || p.B != b64.EncodeToString(sum[:]) || len(p.N) < 16 ||
		!now.Before(exp.Add(passSkew)) || !exp.Before(now.Add(5*time.Minute)) {
		return false
	}
	return passesTaken.take(p.N, exp.Add(passSkew))
}

// serveRelayed answers one request with the dashboard's own handler. With
// passKey (misala.tv handed one over), the dashboard's requests need a
// valid pass.
func serveRelayed(ctx context.Context, h http.Handler, in relayed, passKey ed25519.PublicKey, connector string) relayed {
	out := relayed{ID: in.ID, Headers: map[string]string{}}
	body, err := b64.DecodeString(in.Body)
	if err != nil || !strings.HasPrefix(in.Path, "/") {
		out.Status = http.StatusBadRequest
		return out
	}
	pass := in.Headers["x-misalatv-pass"]
	delete(in.Headers, "x-misalatv-pass")
	// Not linked (or no key to check passes with): nothing but the open
	// ways goes through, never the dashboard unchecked.
	way := in.Headers["x-misalatv-relay"]
	if way != "browser" && way != "phone" && !(in.Method == http.MethodGet && publicFiles[in.Path]) &&
		(passKey == nil || connector == "" || !validPass(pass, passKey, connector, in.Method, in.Path, body)) {
		out.Status = http.StatusUnauthorized
		out.Headers["content-type"] = "text/plain; charset=utf-8"
		out.Body = b64.EncodeToString([]byte("misala.tv did not vouch for this request: open it again from your account"))
		return out
	}
	// The browser extension away from home comes the relay's open way, with
	// no account behind it: only its own calls, which check its token or
	// wait for you to allow a code. (The Worker lets nothing else through
	// that way either.) The phone's widget comes the same way, to read two
	// things with a key good only for them (server/phoneaway.go).
	if (way == "browser" && !BrowserPath(in.Method, in.Path)) || (way == "phone" && !PhonePath(in.Method, in.Path)) {
		out.Status = http.StatusForbidden
		return out
	}
	req, err := http.NewRequestWithContext(ctx, in.Method, "http://127.0.0.1"+in.Path, bytes.NewReader(body))
	if err != nil {
		out.Status = http.StatusBadRequest
		return out
	}
	for k, v := range in.Headers {
		req.Header.Set(k, v)
	}
	req.RemoteAddr = "relay"
	if way == "browser" || way == "phone" {
		req.RemoteAddr = "relay-" + way
	}
	rec := &recorder{h: http.Header{}}
	h.ServeHTTP(rec, req)
	out.Status = rec.status
	if out.Status == 0 {
		out.Status = http.StatusOK
	}
	for k, v := range rec.h {
		out.Headers[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	out.Body = b64.EncodeToString(rec.body.Bytes())
	return out
}

type recorder struct {
	h      http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.h }
func (r *recorder) WriteHeader(s int) {
	if r.status == 0 {
		r.status = s
	}
}
func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(b)
}
