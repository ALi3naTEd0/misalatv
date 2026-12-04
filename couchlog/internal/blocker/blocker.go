// Package blocker is Couchlog's own ad blocker: a small DNS sinkhole for the
// TVs, with a switch per streaming service. A TV points its DNS at this
// computer (Settings → Network, or the router's DHCP) and the names that
// serve ads, tracking and audience measurement get 0.0.0.0 instead.
//
// It is deliberately honest: only apps that fetch their ads from separate
// ad servers can be helped this way. Where the ad is part of the video
// stream (Netflix, Disney+, Prime Video), the switch only stops tracking.
package blocker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Config is the [ads] settings.
type Config struct {
	Enabled  bool
	Listen   string   // "" = :53 (this computer's LAN address, port 53)
	Upstream []string // DNS servers to forward the rest to; empty = the system's
	Services []string // service keys that are on
	Extra    []string // more names to block
	Allow    []string // names never blocked
	// Keep is set when the sinkhole was set up before: it listens even
	// while blocking is off, so a TV pointed here never loses DNS.
	Keep bool
}

// Server answers DNS for the TVs and keeps the counters.
type Server struct {
	// Attr says which device and app a client address is, when Couchlog
	// knows: it credits a blocked query to what is playing.
	Attr func(ip string) (device, app string)

	log  *slog.Logger
	now  func() time.Time
	mu   sync.Mutex
	cfg  Config
	rule *rules
	ctx  context.Context

	udp   net.PacketConn
	tcp   net.Listener
	bound bool

	since   time.Time
	started bool
	lastErr string

	st *stats
}

// New prepares the sinkhole. Nothing listens until Run (or Set with Enabled).
func New(cfg Config, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	s := &Server{log: log, now: time.Now, since: time.Now(), st: newStats()}
	s.cfg = normalize(cfg, nil)
	s.rule = newRules(s.cfg)
	return s
}

// normalize fills what an empty value means without surprising a settings
// file: no listen address is port 53, no list of services is the ones the
// catalog turns on, no upstreams are the system's.
func normalize(c Config, prev *Config) Config {
	if c.Listen == "" {
		c.Listen = ":53"
	}
	if c.Services == nil {
		if prev != nil {
			c.Services = prev.Services
		} else {
			c.Services = defaultServices()
		}
	}
	if len(c.Upstream) == 0 && prev != nil {
		c.Upstream = prev.Upstream
	}
	c.Extra = cleanNames(c.Extra)
	c.Allow = cleanNames(c.Allow)
	return c
}

func defaultServices() []string {
	out := []string{}
	for _, s := range Services {
		if s.On {
			out = append(out, s.Key)
		}
	}
	return out
}

func cleanNames(in []string) []string {
	var out []string
	for _, n := range in {
		n = strings.ToLower(strings.TrimSpace(n))
		n = strings.TrimPrefix(n, "*.")
		n = strings.Trim(n, ".")
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// Run listens until ctx ends. With Enabled false it still waits, so the
// dashboard can turn it on later.
func (s *Server) Run(ctx context.Context) error {
	s.mu.Lock()
	s.ctx = ctx
	on, keep := s.cfg.Enabled, s.cfg.Keep
	s.mu.Unlock()
	if on || keep {
		if err := s.bind(); err != nil {
			s.log.Warn("ads: DNS did not start", "err", err)
		}
	}
	<-ctx.Done()
	s.close()
	return nil
}

// Set applies a changed configuration: a switch turns blocking on or off
// without a restart, and enabling it for the first time starts the listener.
func (s *Server) Set(c Config) error {
	s.mu.Lock()
	c = normalize(c, &s.cfg)
	s.cfg = c
	s.rule = newRules(c)
	on, ctx := c.Enabled, s.ctx
	s.mu.Unlock()
	if !on {
		return nil
	}
	if ctx == nil {
		return errors.New("ads: the server is not running yet")
	}
	return s.bind()
}

func (s *Server) bind() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bound {
		s.lastErr = ""
		return nil
	}
	if s.ctx == nil {
		return errors.New("ads: not running")
	}
	addr := s.cfg.Listen
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("ads: listen %q: %w", addr, err)
	}
	udp, err := net.ListenPacket("udp", addr)
	if err != nil {
		s.lastErr = bindHint(err)
		return err
	}
	tcp, err := net.Listen("tcp", addr)
	if err != nil {
		udp.Close()
		s.lastErr = bindHint(err)
		return err
	}
	s.udp, s.tcp, s.bound, s.lastErr = udp, tcp, true, ""
	if s.cfg.Enabled {
		s.log.Info("ads: blocking DNS", "addr", addr)
	} else {
		s.log.Info("ads: DNS relay (blocking off)", "addr", addr)
	}
	go s.serveUDP(udp)
	go s.serveTCP(tcp)
	return nil
}

// bindHint tells a Linux user what to do when port 53 needs a privilege,
// which is the only reason this normally fails.
func bindHint(err error) string {
	if errors.Is(err, os.ErrPermission) || strings.Contains(err.Error(), "permission denied") {
		return "port 53 needs permission: sudo setcap cap_net_bind_service=+ep ~/.local/bin/couchlog"
	}
	return err.Error()
}

// Config is the blocker's settings right now.
func (s *Server) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Addr is the address the sinkhole is answering on, "" while it is not.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.udp == nil {
		return ""
	}
	return s.udp.LocalAddr().String()
}

func (s *Server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.udp != nil {
		s.udp.Close()
	}
	if s.tcp != nil {
		s.tcp.Close()
	}
	s.udp, s.tcp, s.bound = nil, nil, false
}

func (s *Server) serveUDP(c net.PacketConn) {
	buf := make([]byte, 4096)
	for {
		n, addr, err := c.ReadFrom(buf)
		if err != nil {
			return
		}
		q := append([]byte(nil), buf[:n]...)
		go func() {
			if out := s.handle(q, addr.String(), false); out != nil {
				c.WriteTo(out, addr)
			}
		}()
	}
}

func (s *Server) serveTCP(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go s.handleTCP(c)
	}
}

func (s *Server) handleTCP(c net.Conn) {
	defer c.Close()
	c.SetDeadline(s.now().Add(10 * time.Second))
	for {
		var l [2]byte
		if _, err := ioReadFull(c, l[:]); err != nil {
			return
		}
		n := int(l[0])<<8 | int(l[1])
		if n < 12 || n > 65535 {
			return
		}
		q := make([]byte, n)
		if _, err := ioReadFull(c, q); err != nil {
			return
		}
		out := s.handle(q, c.RemoteAddr().String(), true)
		if out == nil {
			return
		}
		hdr := []byte{byte(len(out) >> 8), byte(len(out))}
		if _, err := c.Write(append(hdr, out...)); err != nil {
			return
		}
	}
}

// ioReadFull is io.ReadFull without the import noise in this file.
func ioReadFull(c net.Conn, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := c.Read(b[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func clientIP(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// handle answers one query: forward it, or make up a blocked answer.
func (s *Server) handle(q []byte, from string, tcp bool) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(q)
	if err != nil || h.Response {
		return nil
	}
	question, err := p.Question()
	if err != nil {
		return nil
	}
	name := strings.ToLower(strings.TrimSuffix(question.Name.String(), "."))
	ip := clientIP(from)

	s.mu.Lock()
	on, service := false, ""
	if s.cfg.Enabled && s.rule != nil {
		on, service = s.rule.blocked(name)
	}
	cfg := s.cfg
	s.mu.Unlock()

	device, app := "", ""
	if s.Attr != nil {
		device, app = s.Attr(ip)
	}
	credit := service
	if k := serviceForApp(app); k != "" {
		credit = k
	}
	s.st.record(name, ip, device, app, credit, on, s.now())

	if !on {
		out, err := s.forward(q, cfg.Upstream, tcp)
		if err != nil {
			s.log.Debug("ads: upstream failed", "name", name, "err", err)
			return failure(h.ID, question)
		}
		return out
	}
	return blockedAnswer(h, question)
}

func (s *Server) forward(q []byte, upstreams []string, tcp bool) ([]byte, error) {
	if len(upstreams) == 0 {
		upstreams = systemUpstreams()
	}
	if len(upstreams) == 0 {
		return nil, errors.New("ads: no upstream DNS server")
	}
	var lastErr error
	for _, up := range upstreams {
		up = withPort(up)
		var out []byte
		var err error
		if tcp {
			out, err = forwardTCP(up, q)
		} else {
			out, err = forwardUDP(up, q)
		}
		if err == nil && len(out) >= 12 {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func forwardUDP(up string, q []byte) ([]byte, error) {
	c, err := net.DialTimeout("udp", up, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Write(q); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func forwardTCP(up string, q []byte) ([]byte, error) {
	c, err := net.DialTimeout("tcp", up, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	hdr := []byte{byte(len(q) >> 8), byte(len(q))}
	if _, err := c.Write(append(hdr, q...)); err != nil {
		return nil, err
	}
	var l [2]byte
	if _, err := ioReadFull(c, l[:]); err != nil {
		return nil, err
	}
	n := int(l[0])<<8 | int(l[1])
	if n < 12 {
		return nil, errors.New("ads: short answer")
	}
	buf := make([]byte, n)
	if _, err := ioReadFull(c, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// blockedAnswer is the answer for a blocked name: 0.0.0.0 for A, :: for
// AAAA, and no record for everything else.
func blockedAnswer(h dnsmessage.Header, q dnsmessage.Question) []byte {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true,
		RecursionDesired: h.RecursionDesired, RecursionAvailable: true})
	b.EnableCompression()
	b.StartQuestions()
	b.Question(q)
	if q.Class == dnsmessage.ClassINET {
		switch q.Type {
		case dnsmessage.TypeA:
			b.StartAnswers()
			b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA,
				Class: dnsmessage.ClassINET, TTL: 60}, dnsmessage.AResource{})
		case dnsmessage.TypeAAAA:
			b.StartAnswers()
			b.AAAAResource(dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeAAAA,
				Class: dnsmessage.ClassINET, TTL: 60}, dnsmessage.AAAAResource{})
		}
	}
	out, err := b.Finish()
	if err != nil {
		return nil
	}
	return out
}

func failure(id uint16, q dnsmessage.Question) []byte {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: id, Response: true,
		RCode: dnsmessage.RCodeServerFailure, RecursionAvailable: true})
	b.StartQuestions()
	b.Question(q)
	out, err := b.Finish()
	if err != nil {
		return nil
	}
	return out
}

// systemUpstreams reads the computer's own resolvers, so the TVs get the
// same answers as this machine for everything that is not blocked.
func systemUpstreams() []string {
	b, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "nameserver" && net.ParseIP(f[1]) != nil {
			out = append(out, withPort(f[1]))
		}
	}
	if len(out) == 0 {
		return []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	return out
}

func withPort(up string) string {
	if _, _, err := net.SplitHostPort(up); err == nil {
		return up
	}
	return net.JoinHostPort(up, "53")
}

// LANAddress is this computer's address on the local network, the one to
// type into a TV's DNS setting.
func LANAddress() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.IsLoopback() {
				continue
			}
			if ip4 := ipnet.IP.To4(); ip4 != nil && ip4.IsPrivate() {
				return ip4.String()
			}
		}
	}
	return ""
}
