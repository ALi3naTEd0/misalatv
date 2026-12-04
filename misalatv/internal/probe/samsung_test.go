package probe

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// a fake Tizen TV on this computer, on free ports
func fakeTV(t *testing.T) (host, rest, tlsPort, dialPort string) {
	t.Helper()
	host = "127.0.0.1"
	var calls atomic.Int32
	restMux := http.NewServeMux()
	restMux.HandleFunc("/api/v2/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device":{"name":"[TV] Sala","modelName":"QN55Q60","wifiMac":"aa:bb:cc:dd:ee:ff","id":"uuid:secret"}}`))
	})
	restMux.HandleFunc("/api/v2/applications/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("id") {
		case "3201907018807": // Netflix opens after a few polls
			running := calls.Add(1) > 2
			if running {
				w.Write([]byte(`{"id":"3201907018807","name":"Netflix","running":true,"visible":true}`))
			} else {
				w.Write([]byte(`{"id":"3201907018807","name":"Netflix","running":false,"visible":false}`))
			}
		case "111299001912":
			w.Write([]byte(`{"id":"111299001912","name":"YouTube","running":false,"visible":false}`))
		default:
			http.NotFound(w, r)
		}
	})
	ws := http.NewServeMux()
	ws.HandleFunc("/api/v2/channels/samsung.remote.control", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		wsjson.Write(ctx, c, map[string]any{"event": "ms.channel.connect", "data": map[string]any{"token": "123"}})
		var req map[string]any
		if wsjson.Read(ctx, c, &req) != nil {
			return
		}
		wsjson.Write(ctx, c, map[string]any{"event": "ed.installedApp.get", "data": map[string]any{"data": []map[string]string{
			{"appId": "3201907018807", "name": "Netflix"}, {"appId": "111299001912", "name": "YouTube"}}}})
		wsjson.Write(ctx, c, map[string]any{"event": "ed.edenApp.update", "data": "x"})
		<-ctx.Done()
	})
	dial := http.NewServeMux()
	dial.HandleFunc("/ws/apps/{app}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("app") == "Netflix" {
			w.Write([]byte(`<service><name>Netflix</name><state>stopped</state></service>`))
			return
		}
		http.NotFound(w, r)
	})
	serve := func(h http.Handler, tls bool) string {
		ln, err := net.Listen("tcp", host+":0")
		if err != nil {
			t.Fatal(err)
		}
		s := &httptest.Server{Listener: ln, Config: &http.Server{Handler: h}}
		if tls {
			s.StartTLS()
		} else {
			s.Start()
		}
		t.Cleanup(s.Close)
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		return port
	}
	return host, serve(restMux, false), serve(ws, true), serve(dial, false)
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestSamsungProbe(t *testing.T) {
	host, rest, tlsPort, dialPort := fakeTV(t)
	var out syncBuf
	p := &Samsung{Host: host, portREST: rest, portTLS: tlsPort, portDIAL: dialPort, Duration: 5500 * time.Millisecond, Every: 300 * time.Millisecond, Out: &out,
		In: strings.NewReader("abrí netflix\n"), Ask: func(string) string { return "" }}
	if err := p.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		`"modelName": "QN55Q60"`,                 // device info
		"ms.channel.connect",                     // paired
		"apps instaladas (2)",                    // installed apps
		"evento ed.edenApp.update",               // pushed events are kept
		"Netflix [3201907018807]: running=false", // first state
		"Netflix [3201907018807]: running=true",  // the change
		"dial   Netflix: stopped",                // DIAL
		"NOTA   abrí netflix",                    // the person's note
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(got, "aa:bb:cc") || strings.Contains(got, "uuid:secret") {
		t.Error("the report must not carry MAC addresses or device ids")
	}
	if n := strings.Count(got, "YouTube [111299001912]"); n != 1 {
		t.Errorf("an unchanged state is written once, got %d\n%s", n, got)
	}
}
