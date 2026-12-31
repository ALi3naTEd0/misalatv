package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Copies keeps a daily copy of the history in your account, if you turn it
// on: sealed on this computer first (seal.go), so misala.tv cannot read it.
// They are copies, not a sync: a computer never changes by itself because
// of one; you restore it.

const (
	keyCopyOn   = "cloud:copy"      // "on"
	keyCopyCode = "cloud:copy_code" // kept to seal each day's; it stays out of the copies themselves (store.accessWhere)
	keyCopyLast = "cloud:copy_last" // when the last one was kept, RFC 3339

	copyEvery = 24 * time.Hour
	copyRetry = time.Hour
	maxCopy   = 6 << 20 // sealed; the Worker takes 8 MB of base64
)

// ErrNotLinked: a copy needs the account it is kept in.
var ErrNotLinked = errors.New("connect your account first")

// Copy is one kept in the account, by this computer or another of yours.
type Copy struct {
	ID   string    `json:"id"`
	Name string    `json:"name"` // the computer
	Size int64     `json:"size"`
	At   time.Time `json:"at"`
	Here bool      `json:"here"` // of this computer
}

// CopyState is what Settings shows.
type CopyState struct {
	On      bool      `json:"on"`
	Linked  bool      `json:"linked"`
	HasCode bool      `json:"has_code"`
	Working bool      `json:"working,omitempty"`
	Last    time.Time `json:"last,omitzero"`
	Error   string    `json:"error,omitempty"`
}

// Copies are this MiSalaTV's copies in the account Link is linked to.
type Copies struct {
	Link *Link
	// Snapshot writes the database without sign-ins (store.Backup).
	Snapshot func(ctx context.Context, w io.Writer) error

	one     sync.Mutex // one copy at a time
	mu      sync.Mutex
	working bool
	err     string
	wake    chan struct{}
	onceW   sync.Once
}

func (c *Copies) wakeup() chan struct{} {
	c.onceW.Do(func() { c.wake = make(chan struct{}, 1) })
	return c.wake
}

func (c *Copies) get(ctx context.Context, k string) string { return c.Link.Settings.Get(ctx, k) }

// State says how the copies go.
func (c *Copies) State(ctx context.Context) CopyState {
	st := CopyState{On: c.get(ctx, keyCopyOn) == "on", Linked: c.get(ctx, keyConnector) != "", HasCode: c.get(ctx, keyCopyCode) != ""}
	st.Last, _ = time.Parse(time.RFC3339, c.get(ctx, keyCopyLast))
	c.mu.Lock()
	defer c.mu.Unlock()
	st.Working, st.Error = c.working, c.err
	return st
}

// Code is this computer's recovery code, made the first time.
func (c *Copies) Code(ctx context.Context) (string, error) {
	if s := c.get(ctx, keyCopyCode); s != "" {
		return s, nil
	}
	s, err := NewCode()
	if err != nil {
		return "", err
	}
	return s, c.Link.Settings.Set(ctx, keyCopyCode, s)
}

// TurnOn starts the daily copy, the first one now.
func (c *Copies) TurnOn(ctx context.Context) error {
	if c.get(ctx, keyConnector) == "" {
		return ErrNotLinked
	}
	if c.get(ctx, keyCopyCode) == "" {
		return errors.New("see your recovery code first")
	}
	if err := c.Link.Settings.Set(ctx, keyCopyOn, "on"); err != nil {
		return err
	}
	_ = c.Link.Settings.Delete(ctx, keyCopyLast)
	select {
	case c.wakeup() <- struct{}{}:
	default:
	}
	return nil
}

// TurnOff stops them; the ones kept stay until you delete them.
func (c *Copies) TurnOff(ctx context.Context) error {
	c.mu.Lock()
	c.err = ""
	c.mu.Unlock()
	return c.Link.Settings.Delete(ctx, keyCopyOn)
}

// DeleteAll stops them, deletes this computer's and forgets the code: the
// next time there is a new one.
func (c *Copies) DeleteAll(ctx context.Context) error {
	if err := c.TurnOff(ctx); err != nil {
		return err
	}
	c.one.Lock() // one on its way would be left behind
	defer c.one.Unlock()
	if err := c.ask(ctx, "copies/delete", "copy-delete:all", map[string]any{"copy": "all"}, nil); err != nil {
		return err
	}
	_ = c.Link.Settings.Delete(ctx, keyCopyLast)
	return c.Link.Settings.Delete(ctx, keyCopyCode)
}

// Delete deletes one, of any computer of the account.
func (c *Copies) Delete(ctx context.Context, id string) error {
	return c.ask(ctx, "copies/delete", "copy-delete:"+id, map[string]any{"copy": id}, nil)
}

// List is every copy in the account, the newest first.
func (c *Copies) List(ctx context.Context) ([]Copy, error) {
	var r struct {
		Copies []struct {
			ID        string `json:"id"`
			Connector string `json:"connector"`
			Name      string `json:"name"`
			Size      int64  `json:"size"`
			At        int64  `json:"created_at"`
		} `json:"copies"`
	}
	if err := c.ask(ctx, "copies", "copies", nil, &r); err != nil {
		return nil, err
	}
	out, me := []Copy{}, c.get(ctx, keyConnector)
	for _, x := range r.Copies {
		out = append(out, Copy{ID: x.ID, Name: x.Name, Size: x.Size, At: time.UnixMilli(x.At).UTC(), Here: x.Connector == me})
	}
	return out, nil
}

// Fetch brings one and opens it into w. With no code typed, this
// computer's own is tried. A typed one that works is kept, if this computer
// has none: the copies go on with the code you already wrote down.
func (c *Copies) Fetch(ctx context.Context, id, typed string, w io.Writer) error {
	code := typed
	if code == "" {
		code = c.get(ctx, keyCopyCode)
	}
	code, err := ReadCode(code)
	if err != nil {
		return err
	}
	var r struct {
		Data string `json:"data"`
	}
	if err := c.ask(ctx, "copies/get", "copy-get:"+id, map[string]any{"copy": id}, &r); err != nil {
		return err
	}
	sealed, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return ErrDamaged
	}
	if err := Open(code, sealed, w); err != nil {
		return err
	}
	if c.get(ctx, keyCopyCode) == "" {
		return c.Link.Settings.Set(ctx, keyCopyCode, code)
	}
	return nil
}

// Now makes a copy and keeps it in the account.
func (c *Copies) Now(ctx context.Context) error {
	c.one.Lock()
	defer c.one.Unlock()
	c.mu.Lock()
	c.working = true
	c.mu.Unlock()
	err := c.keep(ctx)
	c.mu.Lock()
	c.working, c.err = false, ""
	if err != nil {
		c.err = err.Error()
	}
	c.mu.Unlock()
	return err
}

func (c *Copies) keep(ctx context.Context) error {
	if c.get(ctx, keyCopyOn) != "on" {
		return errors.New("the copies in your account are off")
	}
	sealed, err := Seal(c.get(ctx, keyCopyCode), func(w io.Writer) error { return c.Snapshot(ctx, w) })
	if err != nil {
		return err
	}
	if len(sealed) > maxCopy {
		return fmt.Errorf("your history is too big for a copy in the account (%d MB): use Download a backup", len(sealed)>>20)
	}
	body := base64.StdEncoding.EncodeToString(sealed)
	sum := sha256.Sum256([]byte(body))
	q, err := c.sign(ctx, "copy:"+b64.EncodeToString(sum[:]))
	if err != nil {
		return err
	}
	if err := c.send(ctx, "/connector/copy?"+q.Encode(), "text/plain", []byte(body), nil); err != nil {
		return err
	}
	return c.Link.Settings.Set(ctx, keyCopyLast, time.Now().UTC().Format(time.RFC3339))
}

func (c *Copies) sign(ctx context.Context, action string) (url.Values, error) {
	id := c.get(ctx, keyConnector)
	if id == "" {
		return nil, ErrNotLinked
	}
	priv, err := c.Link.key()
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sig := ed25519.Sign(priv, []byte("misalatv:"+action+":"+id+":"+ts))
	return url.Values{"id": {id}, "ts": {ts}, "sig": {b64.EncodeToString(sig)}}, nil
}

func (c *Copies) ask(ctx context.Context, path, action string, in map[string]any, out any) error {
	q, err := c.sign(ctx, action)
	if err != nil {
		return err
	}
	if in == nil {
		in = map[string]any{}
	}
	b, _ := json.Marshal(in)
	return c.send(ctx, "/connector/"+path+"?"+q.Encode(), "application/json", b, out)
}

// send is Link.post for bodies and answers of some MB.
func (c *Copies) send(ctx context.Context, path, kind string, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", c.Link.base()+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", kind)
	req.Header.Set("User-Agent", "MiSalaTV/"+c.Link.Version)
	cl := c.Link.Client
	if cl == nil {
		cl = &http.Client{}
	}
	resp, err := cl.Do(req)
	if err != nil {
		// not err itself: it carries the address with the signature
		return errors.New("misala.tv did not answer")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return errors.New("misala.tv's answer did not arrive whole")
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("misala.tv: %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// due says whether it is time for a copy.
func (c *Copies) due(ctx context.Context, now time.Time) bool {
	st := c.State(ctx)
	return st.On && st.Linked && (st.Last.IsZero() || now.Sub(st.Last) >= copyEvery || st.Last.After(now.Add(time.Hour)))
}

// Run keeps one a day while they are on; one that fails is tried again in an hour.
func (c *Copies) Run(ctx context.Context) {
	wait := time.Minute // MiSalaTV is just starting
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wakeup():
		case <-time.After(wait):
		}
		wait = 10 * time.Minute
		if !c.due(ctx, time.Now()) {
			continue
		}
		if err := c.Now(ctx); err != nil && ctx.Err() == nil {
			c.Link.log().Warn("copy in your account", "err", err, "again_in", copyRetry)
			wait = copyRetry
			continue
		}
		c.Link.log().Info("copy kept in your account")
	}
}
