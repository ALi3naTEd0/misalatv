package blocker

import (
	"strings"
	"sync"
	"time"
)

// rules is the compiled configuration: which names are blocked now, and
// which service each one is credited to.
type rules struct {
	allow []string          // suffixes never blocked
	names map[string]string // blocked name -> service key (or "custom")
}

func newRules(c Config) *rules {
	r := &rules{allow: c.Allow, names: map[string]string{}}
	on := map[string]bool{}
	for _, k := range c.Services {
		on[k] = true
	}
	for _, s := range Services {
		if !on[s.Key] {
			continue
		}
		// Shared ad exchanges are part of every service that is on; the
		// first service in catalog order that lists a name gets the credit.
		for _, n := range append(append([]string{}, s.Own...), Shared...) {
			if _, ok := r.names[n]; !ok {
				r.names[n] = s.Key
			}
		}
	}
	for _, n := range c.Extra {
		r.names[n] = "custom"
	}
	return r
}

// blocked says whether a name is blocked now and which service it belongs
// to. A name matches itself and every name below it, never a name above it:
// ads.example.com blocks www.ads.example.com, not example.com.
func (r *rules) blocked(name string) (bool, string) {
	if r == nil {
		return false, ""
	}
	if suffixIn(r.allow, name) {
		return false, ""
	}
	for n := name; n != ""; {
		if key, ok := r.names[n]; ok {
			return true, key
		}
		i := strings.IndexByte(n, '.')
		if i < 0 {
			break
		}
		n = n[i+1:]
	}
	return false, ""
}

func suffixIn(list []string, name string) bool {
	for _, s := range list {
		if name == s || strings.HasSuffix(name, "."+s) {
			return true
		}
	}
	return false
}

// Event is one blocked query, kept for the "recent" list.
type Event struct {
	At      time.Time `json:"at"`
	Name    string    `json:"name"`
	Service string    `json:"service"`
	Client  string    `json:"client"`
	Device  string    `json:"device,omitempty"`
	App     string    `json:"app,omitempty"`
}

type nameStat struct {
	Service string
	Count   uint64
	Last    time.Time
}

type clientStat struct {
	Device  string
	App     string
	Queries uint64
	Blocked uint64
	Last    time.Time
}

type stats struct {
	mu        sync.Mutex
	queries   uint64
	blocked   uint64
	byName    map[string]*nameStat
	byService map[string]uint64
	clients   map[string]*clientStat
	recent    []Event
}

func newStats() *stats {
	return &stats{byName: map[string]*nameStat{}, byService: map[string]uint64{}, clients: map[string]*clientStat{}}
}

func (st *stats) record(name, ip, device, app, service string, blocked bool, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.queries++
	c := st.clients[ip]
	if c == nil {
		c = &clientStat{}
		st.clients[ip] = c
	}
	c.Queries++
	c.Last = now
	if device != "" {
		c.Device = device
	}
	if app != "" {
		c.App = app
	}
	if !blocked {
		return
	}
	st.blocked++
	c.Blocked++
	ns := st.byName[name]
	if ns == nil {
		ns = &nameStat{Service: service}
		st.byName[name] = ns
	}
	ns.Count++
	ns.Last = now
	if service != "" {
		st.byService[service]++
	}
	st.recent = append(st.recent, Event{At: now, Name: name, Service: service, Client: ip, Device: device, App: app})
	if len(st.recent) > 40 {
		st.recent = st.recent[len(st.recent)-40:]
	}
}

// ServiceStatus is one switch in the Ads screen.
type ServiceStatus struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Level   Level  `json:"level"`
	Note    string `json:"note"`
	On      bool   `json:"on"`
	Blocked uint64 `json:"blocked"`
	Names   int    `json:"names"`
}

// TopName is a blocked name and how often.
type TopName struct {
	Name    string `json:"name"`
	Service string `json:"service"`
	Count   uint64 `json:"count"`
}

// ClientStatus is one device using the sinkhole.
type ClientStatus struct {
	IP      string    `json:"ip"`
	Device  string    `json:"device,omitempty"`
	App     string    `json:"app,omitempty"`
	Queries uint64    `json:"queries"`
	Blocked uint64    `json:"blocked"`
	Last    time.Time `json:"last"`
}

// Status is what the Ads screen reads.
type Status struct {
	Enabled   bool            `json:"enabled"`
	Listening string          `json:"listening"`
	Error     string          `json:"error,omitempty"`
	Since     time.Time       `json:"since"`
	Queries   uint64          `json:"queries"`
	Blocked   uint64          `json:"blocked"`
	Services  []ServiceStatus `json:"services"`
	Top       []TopName       `json:"top"`
	Clients   []ClientStatus  `json:"clients"`
	Recent    []Event         `json:"recent"`
}

// Status snapshots the counters and the switches.
func (s *Server) Status() Status {
	s.mu.Lock()
	cfg, bound, lastErr := s.cfg, s.bound, s.lastErr
	s.mu.Unlock()

	out := Status{Enabled: cfg.Enabled, Since: s.since, Services: []ServiceStatus{}, Top: []TopName{},
		Clients: []ClientStatus{}, Recent: []Event{}}
	if bound {
		out.Listening = cfg.Listen
	}
	out.Error = lastErr
	on := map[string]bool{}
	for _, k := range cfg.Services {
		on[k] = true
	}
	st := s.st
	st.mu.Lock()
	out.Queries, out.Blocked = st.queries, st.blocked
	for _, sv := range Services {
		ss := ServiceStatus{Key: sv.Key, Name: sv.Name, Level: sv.Level, Note: sv.Note, On: on[sv.Key],
			Blocked: st.byService[sv.Key], Names: len(sv.Own) + len(Shared)}
		out.Services = append(out.Services, ss)
	}
	for name, ns := range st.byName {
		out.Top = append(out.Top, TopName{Name: name, Service: ns.Service, Count: ns.Count})
	}
	for ip, c := range st.clients {
		out.Clients = append(out.Clients, ClientStatus{IP: ip, Device: c.Device, App: c.App,
			Queries: c.Queries, Blocked: c.Blocked, Last: c.Last})
	}
	out.Recent = append(out.Recent, st.recent...)
	st.mu.Unlock()

	out.Top = topByCount(out.Top, 12)
	out.Clients = clientsByQueries(out.Clients)
	out.Recent = recentFirst(out.Recent, 12)
	return out
}

func topByCount(t []TopName, n int) []TopName {
	for i := 1; i < len(t); i++ {
		for j := i; j > 0 && t[j].Count > t[j-1].Count; j-- {
			t[j], t[j-1] = t[j-1], t[j]
		}
	}
	if len(t) > n {
		t = t[:n]
	}
	return t
}

func clientsByQueries(c []ClientStatus) []ClientStatus {
	for i := 1; i < len(c); i++ {
		for j := i; j > 0 && c[j].Queries > c[j-1].Queries; j-- {
			c[j], c[j-1] = c[j-1], c[j]
		}
	}
	return c
}

func recentFirst(e []Event, n int) []Event {
	for i := 1; i < len(e); i++ {
		for j := i; j > 0 && e[j].At.After(e[j-1].At); j-- {
			e[j], e[j-1] = e[j-1], e[j]
		}
	}
	if len(e) > n {
		e = e[:n]
	}
	return e
}
