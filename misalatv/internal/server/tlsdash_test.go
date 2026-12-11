package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// One port answers HTTPS with the dashboard's own certificate (the one
// whose fingerprint the apps pin) and plain HTTP for browsers; the
// certificate is kept across restarts.
func TestDashboardHTTPSAndHTTP(t *testing.T) {
	dir := t.TempDir()
	cert, fp, err := dashCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, again, err := dashCert(dir); err != nil || again != fp {
		t.Fatalf("a new certificate on restart: %v %v", again, err)
	}
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := bothListener{raw, &tls.Config{Certificates: []tls.Certificate{cert}}}
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })}
	go hs.Serve(ln)
	defer hs.Close()
	addr := raw.Addr().String()

	var seen string
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			seen = hex.EncodeToString(sum[:])
			return nil
		}}}}
	for _, c := range []struct {
		url string
		tls bool
	}{{"https://" + addr + "/", true}, {"http://" + addr + "/", false}} {
		seen = ""
		resp, err := hc.Get(c.url)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "ok" || (c.tls && seen != fp) || (!c.tls && seen != "") {
			t.Fatalf("%s: %q, certificate %q (pinned %s)", c.url, b, seen, fp)
		}
	}
}

// An app linked before HTTPS gets the certificate with a proof made with
// its own token; without a token it gets nothing.
func TestTVCertForLinkedApp(t *testing.T) {
	s, _ := setupServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	s.runCtx, s.wg = ctx, &wg
	rm := newRemote(ctx, s.Store, "127.0.0.1:7791")
	rm.linkTV, rm.certFP = s.LinkTVApp, "fp"
	s.remote = rm
	tok, _, err := s.LinkTVApp(ctx, "MIBOX4", "192.168.1.249")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	rm.routes(mux)
	s.tvAppRoutes(mux)
	h := guard(rm.gate(mux), nil)
	get := func(auth string) (int, map[string]string) {
		r := httptest.NewRequest("GET", "http://192.168.1.234:7791"+tvCertPath, nil)
		r.RemoteAddr = "192.168.1.249:5000"
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		out := map[string]string{}
		json.NewDecoder(strings.NewReader(w.Body.String())).Decode(&out)
		return w.Code, out
	}
	if code, _ := get(""); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := get("wrong"); code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", code)
	}
	code, out := get(tok)
	m := hmac.New(sha256.New, []byte(tok))
	m.Write([]byte("misalatv-cert:fp"))
	if code != 200 || out["cert"] != "fp" || out["proof"] != hex.EncodeToString(m.Sum(nil)) {
		t.Fatalf("%d %v", code, out)
	}
}

// The launchers' key file is the certificate's public key.
func TestDashCertWritesPublicKey(t *testing.T) {
	dir := t.TempDir()
	cert, _, err := dashCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, pubFile))
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	leaf, _ := x509.ParseCertificate(cert.Certificate[0])
	want, _ := x509.MarshalPKIXPublicKey(leaf.PublicKey)
	if blk == nil || !bytes.Equal(blk.Bytes, want) {
		t.Fatal("the key file is not the certificate's key")
	}
}
