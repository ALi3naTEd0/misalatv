package cloud

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type memSettings struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *memSettings) Get(_ context.Context, k string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[k]
}
func (s *memSettings) Set(_ context.Context, k, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = v
	return nil
}
func (s *memSettings) Delete(_ context.Context, k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, k)
	return nil
}

// fakeCloud links on the second poll and checks signatures as the Worker does.
func fakeCloud(t *testing.T) (*httptest.Server, *bool) {
	srv, linked, _ := fakeCloudNamed(t)
	return srv, linked
}

// fakeCloudNamed also says the name the last check-in carried.
func fakeCloudNamed(t *testing.T) (*httptest.Server, *bool, *string) {
	var pub ed25519.PublicKey
	var name string
	polls, linked := 0, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch r.URL.Path {
		case "/link/start":
			k, _ := b64.DecodeString(in["public_key"].(string))
			pub = k
			json.NewEncoder(w).Encode(map[string]any{"code": "ABC234", "poll": "secret", "expires_in": 600})
		case "/link/poll":
			polls++
			if polls < 2 {
				json.NewEncoder(w).Encode(map[string]any{"state": "waiting"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"state": "linked", "connector": "c1", "account": "you@example.com"})
		case "/connector/hello", "/connector/unlink":
			sig, _ := b64.DecodeString(in["sig"].(string))
			ts := strconv.FormatInt(int64(in["ts"].(float64)), 10)
			action := r.URL.Path[len("/connector/"):]
			if !ed25519.Verify(pub, []byte("misalatv:"+action+":"+in["id"].(string)+":"+ts), sig) {
				http.Error(w, `{"error":"bad signature"}`, 401)
				return
			}
			name, _ = in["name"].(string)
			json.NewEncoder(w).Encode(map[string]any{"linked": linked, "account": "you@example.com", "ok": true, "pass_key": testPassKey})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &linked, &name
}

func TestLinkHelloUnlink(t *testing.T) {
	srv, linked := fakeCloud(t)
	set := &memSettings{m: map[string]string{}}
	l := &Link{URL: srv.URL, DataDir: t.TempDir(), Name: "Titan", Settings: set}
	ctx := context.Background()
	st, err := l.Start(ctx)
	if err != nil || st.State != "waiting" || st.Code != "ABC234" {
		t.Fatalf("%+v %v", st, err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for l.State(ctx).State != "linked" {
		if time.Now().After(deadline) {
			t.Fatal("never linked")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := l.State(ctx); got.Account != "you@example.com" {
		t.Fatalf("%+v", got)
	}
	if err := l.Hello(ctx); err != nil {
		t.Fatalf("signed hello: %v", err)
	}
	if l.passKey(ctx) == nil { // the key relay passes are checked with
		t.Fatal("pass key not kept from the check-in")
	}
	*linked = false // removed on misala.tv
	if err := l.Hello(ctx); err != nil || l.State(ctx).State != "off" {
		t.Fatalf("removed there, still linked here: %v %+v", err, l.State(ctx))
	}
	if l.passKey(ctx) != nil {
		t.Fatal("pass key kept after unlinking")
	}
	_ = set.Set(ctx, keyConnector, "c1")
	if err := l.Unlink(ctx); err != nil || l.State(ctx).State != "off" {
		t.Fatalf("unlink: %v", err)
	}
}

func TestRenameTellsTheAccount(t *testing.T) {
	srv, _, sent := fakeCloudNamed(t)
	set := &memSettings{m: map[string]string{}}
	l := &Link{URL: srv.URL, DataDir: t.TempDir(), Name: "archlinux", Settings: set}
	ctx := context.Background()
	if _, err := l.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for l.State(ctx).State != "linked" {
		if time.Now().After(deadline) {
			t.Fatal("never linked")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := l.Rename(ctx, "  Titan  "); err != nil {
		t.Fatal(err)
	}
	if l.State(ctx).Name != "Titan" || *sent != "Titan" {
		t.Fatalf("state %q, sent %q", l.State(ctx).Name, *sent)
	}
	if err := l.Rename(ctx, ""); err != nil || l.State(ctx).Name != "archlinux" || *sent != "archlinux" {
		t.Fatalf("back to the hostname: %v %q %q", err, l.State(ctx).Name, *sent)
	}
	if err := l.Rename(ctx, strings.Repeat("x", 41)); err == nil {
		t.Fatal("too long accepted")
	}
}

// a fixed Ed25519 public key (32 bytes), as misala.tv hands it over
var testPassKey = b64.EncodeToString(make([]byte, 32))
