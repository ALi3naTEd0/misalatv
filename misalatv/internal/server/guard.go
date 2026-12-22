package server

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// guard keeps other websites away from the dashboard and its API, which
// have no password: they serve whoever reaches them, and a page open in
// your browser can reach 127.0.0.1 too.
//
//   - Cross-site requests that change something (a form or fetch from
//     another site) are refused: http.CrossOriginProtection, from what the
//     browser says (Sec-Fetch-Site, Origin). Tools without a browser (curl,
//     scripts, n8n) send neither and are let through.
//   - A request for a name that is not this computer's is refused: DNS
//     rebinding points an attacker's name at 127.0.0.1 so that their page
//     counts as same-site, but its requests still carry that name. Allowed:
//     localhost, IP addresses, this computer's name (and name.local),
//     Tailscale's *.ts.net, and AllowedHosts from the settings.
func guard(next http.Handler, extra []string) http.Handler {
	allowed := map[string]bool{"localhost": true}
	if h, err := os.Hostname(); err == nil && h != "" {
		h = strings.ToLower(h)
		allowed[h], allowed[h+".local"] = true, true
	}
	for _, h := range extra {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			allowed[h] = true
		}
	}
	cop := http.NewCrossOriginProtection()
	// the browser extension reports from its own origin, with a token
	cop.AddInsecureBypassPattern("POST " + browserEventsPath)
	cop.AddInsecureBypassPattern("POST " + browserPrimePath)
	// and asks to be linked from another computer (you allow it with a code)
	cop.AddInsecureBypassPattern("POST " + browserPairPath)
	inner := cop.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host, allowed) {
			http.Error(w, "MiSalaTV answers only on localhost, an IP address, this computer's name or a Tailscale (.ts.net) name; add others to allowed_hosts in config.toml", http.StatusMisdirectedRequest)
			return
		}
		inner.ServeHTTP(w, r)
	})
}

func hostAllowed(hostport string, allowed map[string]bool) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	switch {
	case host == "":
		return false
	case net.ParseIP(host) != nil:
		return true
	case allowed[host], strings.HasSuffix(host, ".localhost"), strings.HasSuffix(host, ".ts.net"):
		return true
	}
	return false
}
