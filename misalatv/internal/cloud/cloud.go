// Package cloud links this MiSalaTV to an account on misala.tv, so its
// dashboard can be reached from there (the relay, next). Linking is like a
// TV's: MiSalaTV asks the cloud for a code, shows it in Settings, you type
// it on misala.tv signed in, and MiSalaTV learns it was linked. From then
// on it proves who it is by signing with its own Ed25519 key, kept next to
// the database. Nothing about what you watch goes to the cloud, unless you
// turn on the daily copy, and that one is sealed here first (copies.go).
package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultURL is the cloud's address. The one before it, on workers.dev, still
// answers for what was installed earlier.
const DefaultURL = "https://misala.tv"

// Settings is where the link is kept (the store's settings, your user).
type Settings interface {
	Get(ctx context.Context, key string) string
	Set(ctx context.Context, key, value string) error
	Delete(ctx context.Context, key string) error
}

const (
	keyConnector = "cloud:connector"
	keyAccount   = "cloud:account"
	keyName      = "cloud:name"     // the name you gave this computer; "" = Name
	keyPass      = "cloud:pass_key" // misala.tv's key for relay passes (relay.go)
)

// State is what Settings and the menu show.
type State struct {
	State   string    `json:"state"` // off | waiting | linked
	Code    string    `json:"code,omitempty"`
	Expires time.Time `json:"expires,omitempty"`
	Account string    `json:"account,omitempty"` // the account's email
	Relay   bool      `json:"relay,omitempty"`   // reachable from misala.tv now
	Name    string    `json:"name,omitempty"`    // this computer, as the account sees it
	Site    string    `json:"site"`              // the account page, where the code is typed
	Error   string    `json:"error,omitempty"`
}

// Link is this MiSalaTV's link to an account.
type Link struct {
	URL      string // "" = DefaultURL
	DataDir  string
	Name     string // the default name (the computer's hostname)
	Version  string
	Settings Settings
	Log      *slog.Logger
	Client   *http.Client

	mu      sync.Mutex
	relay   bool
	waiting *State
	stop    context.CancelFunc
	err     string
	// cutRelay closes the open relay connection, when there is one
	cutRelay context.CancelFunc
	// pingEvery, in tests: how often the relay asks whether it lives
	pingEvery time.Duration
}

func (l *Link) base() string {
	if l.URL != "" {
		return l.URL
	}
	return DefaultURL
}

func (l *Link) log() *slog.Logger {
	if l.Log != nil {
		return l.Log
	}
	return slog.Default()
}

func (l *Link) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

var b64 = base64.RawURLEncoding

// key is this MiSalaTV's own key, made the first time.
func (l *Link) key() (ed25519.PrivateKey, error) {
	path := filepath.Join(l.DataDir, "cloud.key")
	if b, err := os.ReadFile(path); err == nil && len(b) == ed25519.SeedSize {
		return ed25519.NewKeyFromSeed(b), nil
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(l.DataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, priv.Seed(), 0o600); err != nil {
		return nil, err
	}
	return priv, nil
}

func (l *Link) post(ctx context.Context, path string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", l.base()+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "MiSalaTV/"+l.Version)
	resp, err := l.client().Do(req)
	if err != nil {
		return fmt.Errorf("misala.tv did not answer: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("misala.tv: %s", resp.Status)
	}
	return json.Unmarshal(body, out)
}

// BrowserRelay is where the browser extension reaches this MiSalaTV away
// from home (misala.tv's relay), or "" when it is not linked.
func (l *Link) BrowserRelay(ctx context.Context) string {
	if id := l.Settings.Get(ctx, keyConnector); id != "" {
		return l.base() + "/b/" + id
	}
	return ""
}

// PhoneRelay is where the phone app's widget reads this MiSalaTV away from
// home, or "" when it is not linked.
func (l *Link) PhoneRelay(ctx context.Context) string {
	if id := l.Settings.Get(ctx, keyConnector); id != "" {
		return l.base() + "/p/" + id
	}
	return ""
}

// State says whether this MiSalaTV is linked, or the code it waits with.
func (l *Link) State(ctx context.Context) State {
	st := State{State: "off", Site: l.base() + "/account", Name: l.name(ctx)}
	if id := l.Settings.Get(ctx, keyConnector); id != "" {
		st.State, st.Account = "linked", l.Settings.Get(ctx, keyAccount)
		l.mu.Lock()
		st.Relay = l.relay
		l.mu.Unlock()
		return st
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waiting != nil && time.Now().Before(l.waiting.Expires) {
		w := *l.waiting
		w.Site = st.Site
		return w
	}
	st.Error = l.err
	return st
}

// Start asks for a code and waits, in the background, until it is typed on
// misala.tv (or it expires). A new Start replaces the old code.
func (l *Link) Start(ctx context.Context) (State, error) {
	if l.Settings.Get(ctx, keyConnector) != "" {
		return l.State(ctx), nil
	}
	priv, err := l.key()
	if err != nil {
		return State{}, err
	}
	var r struct {
		Code      string `json:"code"`
		Poll      string `json:"poll"`
		ExpiresIn int    `json:"expires_in"`
	}
	err = l.post(ctx, "/link/start", map[string]string{
		"name": l.name(ctx), "version": l.Version, "public_key": b64.EncodeToString(priv.Public().(ed25519.PublicKey)),
	}, &r)
	if err != nil {
		return State{}, err
	}
	st := State{State: "waiting", Code: r.Code, Expires: time.Now().Add(time.Duration(r.ExpiresIn) * time.Second), Name: l.name(ctx)}
	pctx, cancel := context.WithDeadline(context.Background(), st.Expires)
	l.mu.Lock()
	if l.stop != nil {
		l.stop()
	}
	l.waiting, l.stop, l.err = &st, cancel, ""
	l.mu.Unlock()
	go l.poll(pctx, r.Poll)
	st.Site = l.base() + "/account"
	return st, nil
}

func (l *Link) poll(ctx context.Context, secret string) {
	defer func() {
		l.mu.Lock()
		l.waiting = nil
		l.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		var r struct {
			State     string `json:"state"`
			Connector string `json:"connector"`
			Account   string `json:"account"`
			PassKey   string `json:"pass_key"`
		}
		if err := l.post(ctx, "/link/poll", map[string]string{"poll": secret}, &r); err != nil {
			continue // a blip: ask again
		}
		switch r.State {
		case "linked":
			// the code is spent: drop it before anything else can read the
			// state (unlinked right after, it must say off, not the old code)
			l.mu.Lock()
			l.waiting = nil
			l.mu.Unlock()
			bg := context.Background()
			if err := l.Settings.Set(bg, keyConnector, r.Connector); err != nil {
				l.log().Warn("misala.tv link not saved", "err", err)
				return
			}
			_ = l.Settings.Set(bg, keyAccount, r.Account)
			l.savePassKey(bg, r.PassKey)
			l.log().Info("linked to misala.tv", "account", r.Account)
			if err := l.Hello(bg); err != nil { // so the account sees it at once
				l.log().Debug("misala.tv hello", "err", err)
			}
			return
		case "expired":
			return
		}
	}
}

func (l *Link) signed(ctx context.Context, action string, out any) error {
	id := l.Settings.Get(ctx, keyConnector)
	if id == "" {
		return errors.New("not linked")
	}
	priv, err := l.key()
	if err != nil {
		return err
	}
	ts := time.Now().UnixMilli()
	sig := ed25519.Sign(priv, []byte("misalatv:"+action+":"+id+":"+strconv.FormatInt(ts, 10)))
	return l.post(ctx, "/connector/"+action, map[string]any{"id": id, "ts": ts, "sig": b64.EncodeToString(sig), "version": l.Version, "name": l.name(ctx)}, out)
}

// name is what the account calls this computer: the one you gave it, or
// the hostname.
func (l *Link) name(ctx context.Context) string {
	if n := l.Settings.Get(ctx, keyName); n != "" {
		return n
	}
	return l.Name
}

// Rename names this computer ("" = its hostname again) and, when linked,
// tells misala.tv right away.
func (l *Link) Rename(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 40 {
		return errors.New("a name of 40 characters at most")
	}
	var err error
	if name == "" || name == l.Name {
		err = l.Settings.Delete(ctx, keyName)
	} else {
		err = l.Settings.Set(ctx, keyName, name)
	}
	if err != nil {
		return err
	}
	if l.Settings.Get(ctx, keyConnector) != "" {
		if err := l.Hello(ctx); err != nil {
			l.log().Warn("misala.tv: the new name goes with the next check-in", "err", err)
		}
	}
	return nil
}

// Hello checks in: whether the account still has this MiSalaTV (it can be
// removed from misala.tv), and keeps the account's email current.
func (l *Link) Hello(ctx context.Context) error {
	var r struct {
		Linked  bool   `json:"linked"`
		Account string `json:"account"`
		PassKey string `json:"pass_key"`
	}
	if err := l.signed(ctx, "hello", &r); err != nil {
		return err
	}
	if !r.Linked {
		l.log().Info("misala.tv: this computer was removed from the account")
		return l.forget(ctx)
	}
	l.savePassKey(ctx, r.PassKey)
	return l.Settings.Set(ctx, keyAccount, r.Account)
}

// savePassKey keeps the key misala.tv signs relay passes with, as its
// signed check-in says. An empty one (a misala.tv without passes yet)
// changes nothing.
func (l *Link) savePassKey(ctx context.Context, k string) {
	if b, err := b64.DecodeString(k); err != nil || len(b) != ed25519.PublicKeySize || k == l.Settings.Get(ctx, keyPass) {
		return
	}
	if err := l.Settings.Set(ctx, keyPass, k); err != nil {
		l.log().Warn("misala.tv pass key not saved", "err", err)
	}
}

// passKey is the key relay passes must be signed with, or nil before
// misala.tv has handed one over.
func (l *Link) passKey(ctx context.Context) ed25519.PublicKey {
	b, err := b64.DecodeString(l.Settings.Get(ctx, keyPass))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return b
}

// Unlink takes this MiSalaTV out of the account, here and on misala.tv.
func (l *Link) Unlink(ctx context.Context) error {
	var r struct{}
	if err := l.signed(ctx, "unlink", &r); err != nil && err.Error() != "not linked" {
		l.log().Warn("misala.tv unlink", "err", err) // forgotten here anyway
	}
	return l.forget(ctx)
}

func (l *Link) forget(ctx context.Context) error {
	if err := l.Settings.Delete(ctx, keyConnector); err != nil {
		return err
	}
	// the relay open for the old link closes now, not at its next drop
	l.mu.Lock()
	if l.cutRelay != nil {
		l.cutRelay()
	}
	l.mu.Unlock()
	_ = l.Settings.Delete(ctx, keyPass)
	// the daily copy went to that account: the next one is asked again. The
	// code stays, the copies kept there still open with it
	_ = l.Settings.Delete(ctx, keyCopyOn)
	return l.Settings.Delete(ctx, keyAccount)
}

// Run checks in now and every 15 minutes while linked.
func (l *Link) Run(ctx context.Context) {
	for {
		if l.Settings.Get(ctx, keyConnector) != "" {
			if err := l.Hello(ctx); err != nil && ctx.Err() == nil {
				l.log().Debug("misala.tv hello", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Minute):
		}
	}
}

func (l *Link) setRelay(on bool) {
	l.mu.Lock()
	l.relay = on
	l.mu.Unlock()
}
