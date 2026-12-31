package server

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// The dashboard's own certificate. The apps on the TV and the phone talk to
// MiSalaTV over HTTPS with it, and accept no other: they learn it when they
// link (pairStatus sends it, inside the code's proof), so nobody on the
// network can read or change what they send. Browsers keep plain HTTP on
// the same port: a certificate of its own would only show them a warning.
const (
	certFile = "dashboard-cert.pem"
	keyFile  = "dashboard-key.pem"
	pubFile  = "dashboard-pub.pem" // its public key: what the launchers check
)

// dashCert loads the certificate in dir, making it on first start. fp is
// the hex SHA-256 of the certificate, what the apps pin.
func dashCert(dir string) (cert tls.Certificate, fp string, err error) {
	cp, kp := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	if cert, err = tls.LoadX509KeyPair(cp, kp); err != nil {
		key, kerr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if kerr != nil {
			return cert, "", kerr
		}
		serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
		tmpl := &x509.Certificate{
			SerialNumber: serial,
			Subject:      pkix.Name{CommonName: "MiSalaTV"},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().AddDate(30, 0, 0),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		der, cerr := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if cerr != nil {
			return cert, "", cerr
		}
		kder, merr := x509.MarshalECPrivateKey(key)
		if merr != nil {
			return cert, "", merr
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return cert, "", err
		}
		if err := os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
			return cert, "", err
		}
		if err := os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
			return cert, "", err
		}
		if cert, err = tls.LoadX509KeyPair(cp, kp); err != nil {
			return cert, "", err
		}
	}
	if len(cert.Certificate) == 0 {
		return cert, "", errors.New("dashboard certificate: empty")
	}
	// its public key, for the launchers (misalatv-open, misala.tv.app): they
	// open the dashboard only when the port answers with this key, so a
	// MiSalaTV of another account on 127.0.0.1:7791 is not taken for yours
	if leaf, perr := x509.ParseCertificate(cert.Certificate[0]); perr == nil {
		if pub, merr := x509.MarshalPKIXPublicKey(leaf.PublicKey); merr == nil {
			pp := filepath.Join(dir, pubFile)
			want := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})
			if have, _ := os.ReadFile(pp); !bytes.Equal(have, want) {
				_ = os.WriteFile(pp, want, 0o644)
			}
		}
	}
	sum := sha256.Sum256(cert.Certificate[0])
	return cert, hex.EncodeToString(sum[:]), nil
}

// bothListener answers HTTPS and plain HTTP on one port: a connection that
// opens with a TLS handshake gets TLS.
type bothListener struct {
	net.Listener
	cfg *tls.Config
}

func (l bothListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &sniffConn{Conn: c, cfg: l.cfg}, nil
}

// sniffConn decides on its first read (or write) whether it is TLS.
type sniffConn struct {
	net.Conn
	cfg   *tls.Config
	once  sync.Once
	inner net.Conn
	known atomic.Bool // inner is set
}

func (c *sniffConn) decide() {
	c.once.Do(func() {
		br := bufio.NewReader(c.Conn)
		p := &peeked{Conn: c.Conn, r: br}
		c.inner = p
		if b, err := br.Peek(1); err == nil && b[0] == 0x16 { // a TLS handshake record
			c.inner = tls.Server(p, c.cfg)
		}
		c.known.Store(true)
	})
}

func (c *sniffConn) Read(b []byte) (int, error) {
	c.decide()
	return c.inner.Read(b)
}

func (c *sniffConn) Write(b []byte) (int, error) {
	c.decide()
	return c.inner.Write(b)
}

// Close never waits for the first byte: a connection that said nothing (a
// browser opens some ahead of time) would hold up a restart until it does.
// Closing it under decide ends its wait too.
func (c *sniffConn) Close() error {
	if !c.known.Load() {
		return c.Conn.Close()
	}
	return c.inner.Close()
}

// peeked reads what bufio already took from the connection first.
type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (p *peeked) Read(b []byte) (int, error) { return p.r.Read(b) }
