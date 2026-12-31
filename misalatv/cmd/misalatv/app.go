package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
)

// packaged is "app" in the build for the Microsoft Store (-X main.packaged):
// its Start menu entry runs misalatv.exe with nothing after it.
var packaged string

// appCmd is MiSalaTV opened as an app (the Microsoft Store package): it opens
// the dashboard, and runs MiSalaTV first when it is not running. With
// -background, at sign-in, it only runs it.
func appCmd(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("app", flag.ContinueOnError)
	fs.SetOutput(stderr)
	background := fs.Bool("background", false, "run without opening the dashboard (at sign-in)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	addr, dir := config.DefaultListen, filepath.Dir(defaultDB())
	if cfg, err := config.Load(defaultConfig()); err == nil {
		addr = listenAddr(cfg)
		if cfg.DB != "" {
			dir = filepath.Dir(cfg.DB)
		}
	}
	url := "http://" + addr + "/"
	if mineAnswers(ctx, addr, dir) {
		if !*background {
			openBrowser(url)
		}
		return nil
	}
	if !*background {
		go func() {
			for range 60 {
				if mineAnswers(ctx, addr, dir) {
					openBrowser(url)
					return
				}
				time.Sleep(500 * time.Millisecond)
			}
		}()
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return serverCmd(ctx, []string{"-no-browser", "-log", filepath.Join(cache, "MiSalaTV", "Logs", "misalatv.log")}, stderr)
}

// mineAnswers reports whether this account's own MiSalaTV answers on addr:
// the one with the key it left in dir. Another program or another account's
// MiSalaTV on the same port is not it.
func mineAnswers(ctx context.Context, addr, dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "dashboard-pub.pem"))
	if err != nil {
		return false
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return false
	}
	want := sha256.Sum256(block.Bytes)
	tr := &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // its own certificate, checked by its key below
		VerifyConnection: func(cs tls.ConnectionState) error {
			key, err := x509.MarshalPKIXPublicKey(cs.PeerCertificates[0].PublicKey)
			if err != nil {
				return err
			}
			if sha256.Sum256(key) != want {
				return errors.New("another misala.tv")
			}
			return nil
		},
	}}
	defer tr.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+addr+"/", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}
