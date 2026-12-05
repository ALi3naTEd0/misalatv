package cloud

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestRelayAnswersThroughTheSocket(t *testing.T) {
	got := make(chan relayed, 1)
	signedOK := make(chan bool, 1)
	var link *Link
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
		req, _ := json.Marshal(relayed{ID: "r1", Method: "GET", Path: "/api/v1/status?x=1", Headers: map[string]string{"accept": "application/json"}, Body: ""})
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
	set := &memSettings{m: map[string]string{keyConnector: "c1"}}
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
