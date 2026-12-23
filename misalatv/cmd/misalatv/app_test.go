package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMineAnswersOnlyWithItsOwnKey(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "https://")
	dir := t.TempDir()
	ctx := context.Background()
	if mineAnswers(ctx, addr, dir) {
		t.Error("no key saved: nothing of this account has ever run")
	}
	save := func(der []byte) {
		t.Helper()
		b := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
		if err := os.WriteFile(filepath.Join(dir, "dashboard-pub.pem"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	save([]byte("another account's key"))
	if mineAnswers(ctx, addr, dir) {
		t.Error("another key passed for this account's")
	}
	der, err := x509.MarshalPKIXPublicKey(srv.Certificate().PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	save(der)
	if !mineAnswers(ctx, addr, dir) {
		t.Error("its own MiSalaTV was not recognised")
	}
	srv.Close()
	if mineAnswers(ctx, addr, dir) {
		t.Error("nothing listens there any more")
	}
}

func TestDashURLOpensOnThisComputer(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:7791":    "http://127.0.0.1:7791",
		"0.0.0.0:7791":      "http://127.0.0.1:7791",
		":7791":             "http://127.0.0.1:7791",
		"[::]:7791":         "http://127.0.0.1:7791",
		"192.168.1.20:8000": "http://192.168.1.20:8000",
	} {
		if got := dashURL(addr); got != want {
			t.Errorf("%s: got %s, want %s", addr, got, want)
		}
	}
}
