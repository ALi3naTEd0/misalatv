package blocker

import (
	"context"
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestRulesMatchSuffixAndAllow(t *testing.T) {
	r := newRules(Config{Services: []string{"tubi"}, Allow: []string{"metrics.tubi.io"}, Extra: []string{"custom.example"}})
	for _, name := range []string{"ads.tubi.io", "a.ads.tubi.io", "pubads.g.doubleclick.net"} {
		ok, svc := r.blocked(name)
		if !ok {
			t.Errorf("%s: not blocked", name)
		}
		if svc == "" {
			t.Errorf("%s: no service", name)
		}
	}
	for _, name := range []string{"example.com", "metrics.tubi.io", "x.metrics.tubi.io", "notdoubleclick.net"} {
		if ok, _ := r.blocked(name); ok {
			t.Errorf("%s: blocked, want allowed", name)
		}
	}
	if ok, svc := r.blocked("custom.example"); !ok || svc != "custom" {
		t.Errorf("extra: ok=%v svc=%q", ok, svc)
	}
}

func TestRulesOnlyEnabledServices(t *testing.T) {
	r := newRules(Config{Services: []string{"netflix"}})
	if ok, _ := r.blocked("ads.tubi.io"); ok {
		t.Error("tubi's own name blocked with only netflix on")
	}
	if ok, _ := r.blocked("pubads.g.doubleclick.net"); !ok {
		t.Error("shared ad exchange not blocked with a service on")
	}
}

func TestBlockedAnswer(t *testing.T) {
	q := question("ads.tubi.io", dnsmessage.TypeA)
	h := dnsmessage.Header{ID: 7, RecursionDesired: true}
	out := blockedAnswer(h, q)
	var p dnsmessage.Parser
	hh, err := p.Start(out)
	if err != nil {
		t.Fatal(err)
	}
	if hh.ID != 7 || !hh.Response {
		t.Fatalf("header: %+v", hh)
	}
	if _, err := p.Question(); err != nil {
		t.Fatal(err)
	}
	if err := p.SkipAllQuestions(); err != nil {
		t.Fatal(err)
	}
	a, err := p.Answer()
	if err != nil {
		t.Fatal(err)
	}
	ar, ok := a.Body.(*dnsmessage.AResource)
	if !ok || ar.A != [4]byte{} {
		t.Fatalf("answer: %#v", a.Body)
	}
}

func TestServerBlocksAndForwards(t *testing.T) {
	up, stop := fakeUpstream(t)
	defer stop()
	s := New(Config{Enabled: true, Listen: "127.0.0.1:0", Upstream: []string{up},
		Services: []string{"tubi"}}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	addr := waitAddr(t, s)

	if got := ask(t, addr, "ads.tubi.io"); got != "0.0.0.0" {
		t.Errorf("blocked query: got %s", got)
	}
	if got := ask(t, addr, "example.com"); got != "1.2.3.4" {
		t.Errorf("forwarded query: got %s", got)
	}
	st := s.Status()
	if st.Blocked != 1 || st.Queries != 2 {
		t.Errorf("counters: %+v", st)
	}
	if len(st.Recent) != 1 || st.Recent[0].Name != "ads.tubi.io" || st.Recent[0].Service != "tubi" {
		t.Errorf("recent: %+v", st.Recent)
	}

	// The master switch off forwards everything, even with services on.
	cfg := s.Config()
	cfg.Enabled = false
	if err := s.Set(cfg); err != nil {
		t.Fatal(err)
	}
	if got := ask(t, addr, "ads.tubi.io"); got != "1.2.3.4" {
		t.Errorf("master switch off: got %s, want the forwarded answer", got)
	}
}

func TestKeepListensWhileBlockingOff(t *testing.T) {
	up, stop := fakeUpstream(t)
	defer stop()
	s := New(Config{Enabled: false, Keep: true, Listen: "127.0.0.1:0", Upstream: []string{up},
		Services: []string{"tubi"}}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	addr := waitAddr(t, s)
	if got := ask(t, addr, "ads.tubi.io"); got != "1.2.3.4" {
		t.Errorf("blocking off: got %s, want the forwarded answer", got)
	}
	if st := s.Status(); st.Blocked != 0 {
		t.Errorf("blocked while off: %+v", st)
	}
}

func question(name string, typ dnsmessage.Type) dnsmessage.Question {
	n, _ := dnsmessage.NewName(name + ".")
	return dnsmessage.Question{Name: n, Type: typ, Class: dnsmessage.ClassINET}
}

func query(id uint16, name string, typ dnsmessage.Type) []byte {
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: id, RecursionDesired: true})
	b.StartQuestions()
	b.Question(question(name, typ))
	out, _ := b.Finish()
	return out
}

func ask(t *testing.T, addr, name string) string {
	t.Helper()
	c, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write(query(1, name, dnsmessage.TypeA)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	var p dnsmessage.Parser
	if _, err := p.Start(buf[:n]); err != nil {
		t.Fatal(err)
	}
	p.SkipAllQuestions()
	a, err := p.Answer()
	if err != nil {
		t.Fatal(err)
	}
	return net.IP(a.Body.(*dnsmessage.AResource).A[:]).String()
}

func fakeUpstream(t *testing.T) (string, func()) {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := c.ReadFrom(buf)
			if err != nil {
				return
			}
			var p dnsmessage.Parser
			h, err := p.Start(buf[:n])
			if err != nil {
				continue
			}
			q, err := p.Question()
			if err != nil {
				continue
			}
			b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RecursionAvailable: true})
			b.StartQuestions()
			b.Question(q)
			b.StartAnswers()
			b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60},
				dnsmessage.AResource{A: [4]byte{1, 2, 3, 4}})
			out, _ := b.Finish()
			c.WriteTo(out, addr)
		}
	}()
	return c.LocalAddr().String(), func() { c.Close() }
}

func waitAddr(t *testing.T, s *Server) string {
	t.Helper()
	for i := 0; i < 100; i++ {
		if a := s.Addr(); a != "" {
			return a
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the sinkhole did not start")
	return ""
}
