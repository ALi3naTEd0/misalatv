package cloud

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestRelayAnswersThroughTheSocket(t *testing.T) {
	got := make(chan relayed, 1)
	signedOK := make(chan bool, 1)
	var link *Link
	passPub, passPriv, _ := ed25519.GenerateKey(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		priv, _ := link.key()
		sig, _ := b64.DecodeString(q.Get("sig"))
		signedOK <- q.Get("id") == "c1" && ed25519.Verify(priv.Public().(ed25519.PublicKey), []byte("misalatv:relay:c1:"+q.Get("ts")), sig)
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		req, _ := json.Marshal(relayed{ID: "r1", Method: "GET", Path: "/api/v1/status?x=1", Body: "", Headers: map[string]string{"accept": "application/json",
			"x-misalatv-pass": signPass(passPriv, "c1", "GET", "/api/v1/status?x=1", time.Now().Add(time.Minute))}})
		c.Write(ctx, websocket.MessageText, req)
		_, msg, err := c.Read(ctx)
		if err != nil {
			return
		}
		var a relayed
		json.Unmarshal(msg, &a)
		got <- a
	}))
	defer srv.Close()
	set := &memSettings{m: map[string]string{keyConnector: "c1", keyPass: b64.EncodeToString(passPub)}}
	link = &Link{URL: srv.URL, DataDir: t.TempDir(), Settings: set}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" || r.URL.Query().Get("x") != "1" || r.Header.Get("Accept") != "application/json" || r.Header.Get("Cookie") != "" {
			http.Error(w, "wrong request "+r.URL.String(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go link.Relay(ctx, h)
	select {
	case ok := <-signedOK:
		if !ok {
			t.Fatal("relay not opened with its id and signature")
		}
	case <-ctx.Done():
		t.Fatal("relay never opened")
	}
	select {
	case a := <-got:
		body, _ := b64.DecodeString(a.Body)
		if a.ID != "r1" || a.Status != 200 || a.Headers["content-type"] != "application/json" || string(body) != `{"ok":true}` {
			t.Fatalf("%+v %s", a, body)
		}
	case <-ctx.Done():
		t.Fatal("no answer")
	}
}

// The browser extension away from home only reaches its own three calls.
func TestRelayBrowserOnlyItsCalls(t *testing.T) {
	var got []string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+" "+r.RemoteAddr+" "+r.Header.Get("Authorization"))
	})
	ctx := context.Background()
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"POST", "/api/v1/browser/events", true},
		{"POST", "/api/v1/browser/pair", true},
		{"GET", "/api/v1/browser/pair/abc", true},
		{"GET", "/api/v1/status", false},
		{"POST", "/api/v1/remote/pending/abc", false},
		{"GET", "/api/v1/browser/pair/abc/../../status", false},
		{"DELETE", "/api/v1/browser/events", false},
	} {
		got = nil
		out := serveRelayed(ctx, h, relayed{ID: "1", Method: c.method, Path: c.path, Headers: map[string]string{"x-misalatv-relay": "browser", "authorization": "Bearer t"}}, nil, "c1")
		if c.ok != (out.Status != http.StatusForbidden) || c.ok != (len(got) == 1) {
			t.Fatalf("%s %s: status %d, served %v", c.method, c.path, out.Status, got)
		}
		if c.ok && got[0] != c.method+" "+c.path+" relay-browser Bearer t" {
			t.Fatalf("served as %q", got[0])
		}
	}
	// the dashboard's own way (your account) is not limited
	pub, priv, _ := ed25519.GenerateKey(nil)
	got = nil
	in := relayed{ID: "2", Method: "GET", Path: "/api/v1/status", Headers: map[string]string{"x-misalatv-pass": signPass(priv, "c1", "GET", "/api/v1/status", time.Now().Add(time.Minute))}}
	if out := serveRelayed(ctx, h, in, pub, "c1"); out.Status != 200 || len(got) != 1 || !strings.Contains(got[0], " relay ") {
		t.Fatalf("dashboard: %d %v", out.Status, got)
	}
}

// The phone's widget away from home only reads what plays and Up next.
func TestRelayPhoneOnlyItsReads(t *testing.T) {
	var got []string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path+" "+r.RemoteAddr+" "+r.Header.Get("Authorization"))
	})
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/api/v1/now", true},
		{"GET", "/api/v1/upnext", true},
		{"POST", "/api/v1/now", false},
		{"GET", "/api/v1/now?x=1", false},
		{"GET", "/api/v1/status", false},
		{"GET", "/api/v1/now/../status", false},
		{"POST", "/api/v1/browser/pair", false},
		{"POST", "/api/v1/app/dashboard", false},
	} {
		got = nil
		out := serveRelayed(context.Background(), h, relayed{ID: "1", Method: c.method, Path: c.path, Headers: map[string]string{"x-misalatv-relay": "phone", "authorization": "Bearer k"}}, nil, "c1")
		if c.ok != (out.Status == http.StatusOK) || c.ok != (len(got) == 1) {
			t.Fatalf("%s %s: status %d, served %v", c.method, c.path, out.Status, got)
		}
		if c.ok && got[0] != c.path+" relay-phone Bearer k" {
			t.Fatalf("served as %q", got[0])
		}
	}
}

// Not linked any more (the pass key and the link are gone): the dashboard
// is closed to the relay; the extension's own calls and the public files
// still answer.
func TestRelayClosedWhenNotLinked(t *testing.T) {
	served := 0
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { served++ })
	ctx := context.Background()
	pub, priv, _ := ed25519.GenerateKey(nil)
	for _, c := range []struct {
		name      string
		in        relayed
		key       ed25519.PublicKey
		connector string
		ok        bool
	}{
		{"no key", relayed{ID: "1", Method: "GET", Path: "/api/v1/status", Headers: map[string]string{}}, nil, "c1", false},
		{"unlinked", relayed{ID: "1", Method: "GET", Path: "/api/v1/status", Headers: map[string]string{"x-misalatv-pass": signPass(priv, "", "GET", "/api/v1/status", time.Now().Add(time.Minute))}}, pub, "", false},
		{"public file", relayed{ID: "1", Method: "GET", Path: "/manifest.json", Headers: map[string]string{}}, nil, "", true},
		{"extension", relayed{ID: "1", Method: "POST", Path: "/api/v1/browser/events", Headers: map[string]string{"x-misalatv-relay": "browser"}}, nil, "", true},
	} {
		served = 0
		out := serveRelayed(ctx, h, c.in, c.key, c.connector)
		if c.ok != (served == 1) {
			t.Fatalf("%s: status %d, served %d", c.name, out.Status, served)
		}
	}
}

// Unlinking closes the relay connection that is open at that moment.
func TestUnlinkCutsTheRelay(t *testing.T) {
	closed := make(chan struct{})
	opened := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		opened <- struct{}{}
		if _, _, err := c.Read(r.Context()); err != nil {
			close(closed)
		}
	}))
	defer srv.Close()
	set := &memSettings{m: map[string]string{keyConnector: "c1"}}
	link := &Link{URL: srv.URL, DataDir: t.TempDir(), Settings: set}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go link.Relay(ctx, http.NotFoundHandler())
	select {
	case <-opened:
	case <-ctx.Done():
		t.Fatal("relay never opened")
	}
	if err := link.forget(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the relay stayed open after unlinking")
	}
}

var nonces int

func signPass(priv ed25519.PrivateKey, c, m, p string, exp time.Time, body ...string) string {
	nonces++
	sum := sha256.Sum256([]byte(strings.Join(body, "")))
	raw, _ := json.Marshal(map[string]any{"c": c, "u": "u1", "m": m, "p": p, "b": b64.EncodeToString(sum[:]), "n": fmt.Sprintf("nonce-%012d", nonces), "exp": exp.UnixMilli()})
	payload := b64.EncodeToString(raw)
	return payload + "." + b64.EncodeToString(ed25519.Sign(priv, []byte(payload)))
}

// With misala.tv's pass key, the dashboard's requests need its pass: for
// this MiSalaTV, this method and path, and fresh. The relay cannot forge one.
func TestRelayNeedsThePass(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	served := 0
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Misalatv-Pass") != "" {
			t.Error("the pass reached the dashboard")
		}
		served++
	})
	ctx := context.Background()
	soon := time.Now().Add(time.Minute)
	for _, c := range []struct {
		name, method, path, pass, body string
		ok                             bool
	}{
		{"valid", "GET", "/api/v1/now?x=1", signPass(priv, "c1", "GET", "/api/v1/now?x=1", soon), "", true},
		{"valid body", "POST", "/api/v1/x", signPass(priv, "c1", "POST", "/api/v1/x", soon, `{"a":1}`), `{"a":1}`, true},
		{"body changed", "POST", "/api/v1/x", signPass(priv, "c1", "POST", "/api/v1/x", soon, `{"a":1}`), `{"a":2}`, false},
		{"none", "GET", "/api/v1/now", "", "", false},
		{"other key", "GET", "/api/v1/now", signPass(other, "c1", "GET", "/api/v1/now", soon), "", false},
		{"other MiSalaTV", "GET", "/api/v1/now", signPass(priv, "c2", "GET", "/api/v1/now", soon), "", false},
		{"other path", "GET", "/api/v1/remote", signPass(priv, "c1", "GET", "/api/v1/now", soon), "", false},
		{"other method", "DELETE", "/api/v1/now", signPass(priv, "c1", "GET", "/api/v1/now", soon), "", false},
		{"expired", "GET", "/api/v1/now", signPass(priv, "c1", "GET", "/api/v1/now", time.Now().Add(-5*time.Minute)), "", false},
		{"public file", "GET", "/manifest.json", "", "", true},
	} {
		served = 0
		in := relayed{ID: "1", Method: c.method, Path: c.path, Headers: map[string]string{}, Body: b64.EncodeToString([]byte(c.body))}
		if c.pass != "" {
			in.Headers["x-misalatv-pass"] = c.pass
		}
		out := serveRelayed(ctx, h, in, pub, "c1")
		if c.ok != (served == 1) || c.ok == (out.Status == http.StatusUnauthorized) {
			t.Fatalf("%s: status %d, served %d", c.name, out.Status, served)
		}
	}
	// a pass works once: the relay cannot play it again
	p := signPass(priv, "c1", "DELETE", "/api/v1/x", soon)
	for i, want := range []bool{true, false} {
		served = 0
		serveRelayed(ctx, h, relayed{ID: "2", Method: "DELETE", Path: "/api/v1/x", Headers: map[string]string{"x-misalatv-pass": p}}, pub, "c1")
		if (served == 1) != want {
			t.Fatalf("use %d of the same pass: served %d", i+1, served)
		}
	}
}

// A big answer goes in pieces under the message limit, and they add up to it.
func TestBigAnswerInPieces(t *testing.T) {
	body := []byte(strings.Repeat("0123456789", answerPiece/4)) // 2.5 pieces
	ps := pieces(relayed{ID: "x", Status: 200, Headers: map[string]string{"content-type": "text/csv"}, Body: b64.EncodeToString(body)})
	if len(ps) != 3 || ps[0].Status != 200 || ps[0].Headers["content-type"] != "text/csv" || !ps[0].More || !ps[1].More || ps[2].More {
		t.Fatalf("%d pieces: %+v", len(ps), ps[2])
	}
	var all []byte
	for _, p := range ps {
		b, _ := b64.DecodeString(p.Body)
		if len(b) > answerPiece || p.ID != "x" {
			t.Fatal("piece too big or without its id")
		}
		all = append(all, b...)
	}
	if string(all) != string(body) {
		t.Fatal("pieces do not add up")
	}
	if small := pieces(relayed{ID: "y", Status: 204}); len(small) != 1 || small[0].More {
		t.Fatal("a small answer is one message")
	}
}

// A connection that dies without a word is noticed and opened again; one
// that answers late once, or answers at all, is left alone.
func TestRelayNoticesADeadConnection(t *testing.T) {
	for _, c := range []struct {
		name string
		pong func(n int) bool // whether the nth ping is answered
		cut  bool
	}{
		{"dead", func(int) bool { return false }, true},
		{"alive", func(int) bool { return true }, false},
		{"loses two of three", func(n int) bool { return n%3 == 0 }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			closed := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer ws.CloseNow()
				defer close(closed)
				for n := 1; ; n++ {
					if _, _, err := ws.Read(ctx); err != nil {
						return
					}
					if c.pong(n) {
						ws.Write(ctx, websocket.MessageText, []byte("pong"))
					}
				}
			}))
			defer srv.Close()
			link := &Link{URL: srv.URL, DataDir: t.TempDir(), Settings: &memSettings{m: map[string]string{keyConnector: "c1"}}, pingEvery: 50 * time.Millisecond}
			done := make(chan struct{})
			go func() { link.relayOnce(ctx, http.NotFoundHandler()); close(done) }()
			select {
			case <-closed:
				if !c.cut {
					t.Error("cut a connection that answers")
				}
			case <-time.After(time.Second):
				if c.cut {
					t.Error("a dead connection was not noticed")
				}
			}
			cancel()
			<-done
		})
	}
}
