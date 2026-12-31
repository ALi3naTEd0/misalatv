// Package probe finds out what a TV MiSalaTV does not support yet tells
// about itself, so support can be built on what the TV really says.
//
// Samsung (Tizen) is probed every way it may answer, and only changes are
// written, with the time: the local REST API (device info, each app's
// running/visible state), the remote-control WebSocket (pairing, the
// installed apps, anything the TV pushes), DIAL app states, the DLNA
// renderer's transport state, and optionally SmartThings. The person
// running it types notes ("opened Netflix") that land in the same report.
// It only reads: it never sends a key or launches an app.
package probe

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Samsung is one probe run.
type Samsung struct {
	Host       string        // TV address; "" = look for it
	Duration   time.Duration // how long to watch
	Every      time.Duration // how often to ask (3 s if 0)
	SmartThing string        // SmartThings personal access token; "" = skipped
	Out        io.Writer     // the report (also shown)
	In         io.Reader     // notes typed by the person
	Ask        func(prompt string) string

	// the TV's ports: REST, REST over TLS + remote WebSocket, DIAL ("" = Samsung's)
	portREST, portTLS, portDIAL string

	start time.Time
	mu    sync.Mutex
	last  map[string]string
	http  *http.Client
}

// known are Tizen app ids, used when the TV does not list its apps.
var known = map[string]string{
	"3201907018807": "Netflix", "11101200001": "Netflix (old id)", "111299001912": "YouTube",
	"3201910019365": "Prime Video", "3201512006785": "Prime Video (old id)", "3201901017640": "Disney+",
	"3201807016597": "Apple TV", "3201512006963": "Plex", "3201606009684": "Spotify",
	"3201601007230": "Max", "3201601007625": "Hulu", "3201710014981": "Paramount+",
	"3201808016802": "Pluto TV", "3201504001965": "Tubi", "3202203026841": "ViX",
}

var dialApps = []string{"Netflix", "YouTube", "AmazonInstantVideo", "PrimeVideo", "DisneyPlus", "Max", "HBOMax", "Plex", "Spotify"}

// Run probes until Duration passes, ctx ends or the person types "fin".
func (p *Samsung) Run(ctx context.Context) error {
	p.start = time.Now()
	p.last = map[string]string{}
	p.http = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	if p.Every <= 0 {
		p.Every = 3 * time.Second
	}
	if p.portREST == "" {
		p.portREST, p.portTLS, p.portDIAL = "8001", "8002", "8080"
	}
	ctx, cancel := context.WithTimeout(ctx, p.Duration)
	defer cancel()
	p.logf("info", "misala.tv: sonda de Samsung, %s", time.Now().Format("2006-01-02 15:04:05 MST"))

	// 1. find the TV
	if p.Host == "" {
		p.say("Buscando teles Samsung en tu red…")
		found := findSamsung(ctx)
		for _, f := range found {
			p.logf("ssdp", "encontrada: %s", f)
		}
		switch {
		case len(found) == 1:
			p.Host = found[0].host
		case len(found) > 1:
			for i, f := range found {
				p.say(fmt.Sprintf("  %d) %s", i+1, f))
			}
			ans := strings.TrimSpace(p.Ask("¿Cuál es tu tele? Escribe el número: "))
			var n int
			fmt.Sscan(ans, &n)
			if n >= 1 && n <= len(found) {
				p.Host = found[n-1].host
			}
		}
		if p.Host == "" {
			p.Host = strings.TrimSpace(p.Ask("No la encontré sola. Escribe la IP de la tele (Configuración → Red → Estado de la red), p. ej. 192.168.1.50: "))
		}
	}
	if p.Host == "" {
		return fmt.Errorf("sin dirección de la tele")
	}
	p.logf("info", "tele: %s", p.Host)

	// 2. device info (no pairing needed)
	p.deviceInfo(ctx)

	// 3. pairing + installed apps + pushed events
	apps := p.remote(ctx, cancel)
	if len(apps) == 0 {
		p.logf("info", "sin lista de apps de la tele: uso ids conocidos")
		apps = known
	}

	// 4. DLNA renderer
	avt := p.findAVTransport(ctx)

	// 5. SmartThings
	var stDevices []string
	if p.SmartThing != "" {
		stDevices = p.smartThingsDevices(ctx)
	}

	p.say(`
Listo. Ahora usa la tele normalmente durante unos minutos, por ejemplo:
  1. Abre Netflix y pon algo. Pausa unos segundos y sigue.
  2. Sal al inicio. Abre YouTube y pon un video.
  3. Abre otra app que uses (Disney+, Prime, Max, Plex…).
  4. Apaga la tele con el control y vuelve a prenderla.
Cada vez que hagas algo, escribe aquí qué hiciste y Enter (ej. "abrí netflix").
Escribe "fin" y Enter para terminar.
`)
	go p.notes(ctx, cancel)

	tick := time.NewTicker(p.Every)
	defer tick.Stop()
	stTick := time.NewTicker(10 * time.Second)
	defer stTick.Stop()
	p.pollApps(ctx, apps)
	p.pollDIAL(ctx)
	p.pollAVT(ctx, avt)
	if len(stDevices) > 0 {
		p.pollSmartThings(ctx, stDevices)
	}
	for {
		select {
		case <-ctx.Done():
			p.logf("info", "fin de la sonda")
			return nil
		case <-tick.C:
			p.pollApps(ctx, apps)
			p.pollDIAL(ctx)
			p.pollAVT(ctx, avt)
		case <-stTick.C:
			if len(stDevices) > 0 {
				p.pollSmartThings(ctx, stDevices)
			}
		}
	}
}

func (p *Samsung) say(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintln(p.Out, s)
}

func (p *Samsung) logf(kind, format string, a ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	d := time.Since(p.start).Round(time.Second)
	fmt.Fprintf(p.Out, "[%02d:%02d] %-6s %s\n", int(d.Minutes()), int(d.Seconds())%60, kind, fmt.Sprintf(format, a...))
}

// change logs value under key only when it differs from the last one.
func (p *Samsung) change(kind, key, value string) {
	p.mu.Lock()
	old, seen := p.last[kind+"|"+key]
	p.last[kind+"|"+key] = value
	p.mu.Unlock()
	if seen && old == value {
		return
	}
	p.logf(kind, "%s: %s", key, value)
}

func (p *Samsung) notes(ctx context.Context, cancel context.CancelFunc) {
	sc := bufio.NewScanner(p.In)
	for sc.Scan() {
		t := strings.TrimSpace(sc.Text())
		if t == "" {
			continue
		}
		if strings.EqualFold(t, "fin") {
			cancel()
			return
		}
		p.logf("NOTA", "%s", t)
		if ctx.Err() != nil {
			return
		}
	}
}

func (p *Samsung) get(ctx context.Context, u string, hdr map[string]string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	hc := p.http
	if req.URL.Hostname() == "api.smartthings.com" {
		// the SmartThings cloud has a real certificate: its token goes only
		// over a checked connection (the TV's own ports are self-signed)
		hc = &http.Client{Timeout: p.http.Timeout}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b, nil
}

var reMAC = regexp.MustCompile(`(?i)\b([0-9a-f]{2}:){5}[0-9a-f]{2}\b`)

// redact keeps the report shareable: no MAC addresses or device ids.
func redact(b []byte) string {
	s := reMAC.ReplaceAllString(string(b), "xx:xx:xx:xx:xx:xx")
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) == nil {
		scrub(m)
		out, _ := json.MarshalIndent(m, "", "  ")
		return string(out)
	}
	return s
}

func scrub(m map[string]any) {
	for k, v := range m {
		switch strings.ToLower(k) {
		case "id", "duid", "udn", "wifimac", "ip", "token", "networktype_ssid", "ssid":
			m[k] = "…"
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			scrub(sub)
		}
	}
}

func (p *Samsung) deviceInfo(ctx context.Context) {
	for _, u := range []string{"http://" + p.Host + ":" + p.portREST + "/api/v2/", "https://" + p.Host + ":" + p.portTLS + "/api/v2/"} {
		code, b, err := p.get(ctx, u, nil)
		if err != nil {
			p.logf("info", "%s → %v", u, err)
			continue
		}
		p.logf("info", "%s → %d\n%s", u, code, redact(b))
		if code == 200 {
			return
		}
	}
}

// remote pairs over the remote-control WebSocket (the TV asks to allow it),
// asks for the installed apps, and keeps logging whatever the TV pushes.
func (p *Samsung) remote(ctx context.Context, cancel context.CancelFunc) map[string]string {
	name := base64.StdEncoding.EncodeToString([]byte("MiSalaTV"))
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	var conn *websocket.Conn
	for _, u := range []string{
		"wss://" + p.Host + ":" + p.portTLS + "/api/v2/channels/samsung.remote.control?name=" + url.QueryEscape(name),
		"ws://" + p.Host + ":" + p.portREST + "/api/v2/channels/samsung.remote.control?name=" + url.QueryEscape(name),
	} {
		p.say("Conectando con la tele… si aparece un aviso en la pantalla, elige PERMITIR con el control.")
		dctx, dcancel := context.WithTimeout(ctx, 10*time.Second)
		c, _, err := websocket.Dial(dctx, u, &websocket.DialOptions{HTTPClient: hc})
		dcancel()
		if err != nil {
			p.logf("ws", "%s → %v", strings.SplitN(u, "?", 2)[0], err)
			continue
		}
		c.SetReadLimit(8 << 20)
		// the first message says whether the TV allowed us (it waits for the prompt)
		rctx, rcancel := context.WithTimeout(ctx, 40*time.Second)
		_, msg, err := c.Read(rctx)
		rcancel()
		if err != nil {
			p.logf("ws", "sin respuesta: %v", err)
			c.CloseNow()
			continue
		}
		ev := event(msg)
		p.logf("ws", "%s → %s", strings.SplitN(u, "?", 2)[0], ev)
		if ev != "ms.channel.connect" {
			p.logf("ws", "respuesta: %s", redact(msg))
			c.CloseNow()
			continue
		}
		conn = c
		break
	}
	if conn == nil {
		return nil
	}
	appsCh := make(chan map[string]string, 1)
	go func() {
		defer conn.CloseNow()
		for {
			_, msg, err := conn.Read(ctx)
			if err != nil {
				if ctx.Err() == nil {
					p.logf("ws", "conexión cerrada: %v", err)
				}
				return
			}
			switch ev := event(msg); ev {
			case "ed.installedApp.get":
				var r struct {
					Data struct {
						Data []struct {
							AppID string `json:"appId"`
							Name  string `json:"name"`
						} `json:"data"`
					} `json:"data"`
				}
				json.Unmarshal(msg, &r)
				apps := map[string]string{}
				var names []string
				for _, a := range r.Data.Data {
					apps[a.AppID] = a.Name
					names = append(names, a.Name+" ("+a.AppID+")")
				}
				sort.Strings(names)
				p.logf("ws", "apps instaladas (%d): %s", len(apps), strings.Join(names, ", "))
				select {
				case appsCh <- apps:
				default:
				}
			default:
				p.logf("ws", "evento %s: %s", ev, compact(redact(msg)))
			}
		}
	}()
	req := map[string]any{"method": "ms.channel.emit", "params": map[string]any{"event": "ed.installedApp.get", "to": "host"}}
	b, _ := json.Marshal(req)
	conn.Write(ctx, websocket.MessageText, b)
	select {
	case apps := <-appsCh:
		return apps
	case <-time.After(8 * time.Second):
		p.logf("ws", "la tele no dio su lista de apps")
		return nil
	case <-ctx.Done():
		return nil
	}
}

func event(msg []byte) string {
	var e struct {
		Event string `json:"event"`
	}
	json.Unmarshal(msg, &e)
	if e.Event == "" {
		return "?"
	}
	return e.Event
}

func compact(s string) string {
	var b bytes.Buffer
	if json.Compact(&b, []byte(s)) == nil {
		s = b.String()
	}
	if len(s) > 600 {
		s = s[:600] + "…"
	}
	return s
}

// pollApps asks the REST API for each app's state; which port answers is
// part of what the probe finds out.
func (p *Samsung) pollApps(ctx context.Context, apps map[string]string) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for id, name := range apps {
		wg.Add(1)
		sem <- struct{}{}
		go func(id, name string) {
			defer wg.Done()
			defer func() { <-sem }()
			val := ""
			for _, base := range []string{"http://" + p.Host + ":" + p.portREST, "https://" + p.Host + ":" + p.portTLS} {
				code, b, err := p.get(ctx, base+"/api/v2/applications/"+id, nil)
				if err != nil {
					val = "error: " + shortErr(err)
					continue
				}
				if code != 200 {
					val = fmt.Sprintf("HTTP %d", code)
					continue
				}
				var st struct {
					Running *bool `json:"running"`
					Visible *bool `json:"visible"`
				}
				if json.Unmarshal(b, &st) == nil && st.Running != nil {
					val = fmt.Sprintf("running=%v visible=%v (%s)", *st.Running, st.Visible != nil && *st.Visible, base[strings.LastIndex(base, ":")+1:])
				} else {
					val = compact(string(b))
				}
				break
			}
			if ctx.Err() == nil {
				p.change("app", name+" ["+id+"]", val)
			}
		}(id, name)
	}
	wg.Wait()
}

var reDIALState = regexp.MustCompile(`<state>([^<]*)</state>`)

func (p *Samsung) pollDIAL(ctx context.Context) {
	for _, app := range dialApps {
		code, b, err := p.get(ctx, "http://"+p.Host+":"+p.portDIAL+"/ws/apps/"+app, nil)
		val := ""
		switch {
		case err != nil:
			val = "error: " + shortErr(err)
		case code != 200:
			val = fmt.Sprintf("HTTP %d", code)
		default:
			if m := reDIALState.FindSubmatch(b); m != nil {
				val = string(m[1])
			} else {
				val = compact(string(b))
			}
		}
		if ctx.Err() == nil {
			p.change("dial", app, val)
		}
	}
}

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	return s
}

// ---- DLNA

type avTransport struct{ control string }

func (p *Samsung) findAVTransport(ctx context.Context) *avTransport {
	rs, _ := ssdpSearch(ctx, "urn:schemas-upnp-org:service:AVTransport:1", 3*time.Second)
	for _, r := range rs {
		if lu, err := url.Parse(r.location); err != nil || lu.Hostname() != p.Host {
			continue // only the TV's own description
		}
		code, b, err := p.get(ctx, r.location, nil)
		if err != nil || code != 200 {
			continue
		}
		var d struct {
			Services []struct {
				Type    string `xml:"serviceType"`
				Control string `xml:"controlURL"`
			} `xml:"device>serviceList>service"`
		}
		if xml.Unmarshal(b, &d) != nil {
			continue
		}
		for _, s := range d.Services {
			if strings.Contains(s.Type, "AVTransport") {
				base, _ := url.Parse(r.location)
				ref, err := url.Parse(s.Control)
				if base == nil || err != nil {
					continue
				}
				cu := base.ResolveReference(ref)
				if cu.Hostname() != p.Host {
					continue // a control address elsewhere: not the TV's
				}
				c := cu.String()
				p.logf("dlna", "renderer: %s", c)
				return &avTransport{control: c}
			}
		}
	}
	p.logf("dlna", "sin renderer DLNA")
	return nil
}

var reTransport = regexp.MustCompile(`<CurrentTransportState>([^<]*)</CurrentTransportState>`)

func (p *Samsung) pollAVT(ctx context.Context, a *avTransport) {
	if a == nil {
		return
	}
	body := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:GetTransportInfo xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"><InstanceID>0</InstanceID></u:GetTransportInfo></s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.control, strings.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"urn:schemas-upnp-org:service:AVTransport:1#GetTransportInfo"`)
	val := ""
	resp, err := p.http.Do(req)
	if err != nil {
		val = "error: " + shortErr(err)
	} else {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if m := reTransport.FindSubmatch(b); m != nil {
			val = string(m[1])
		} else {
			val = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}
	if ctx.Err() == nil {
		p.change("dlna", "transport", val)
	}
}

// ---- SmartThings

func (p *Samsung) smartThingsDevices(ctx context.Context) []string {
	code, b, err := p.get(ctx, "https://api.smartthings.com/v1/devices", map[string]string{"Authorization": "Bearer " + p.SmartThing})
	if err != nil || code != 200 {
		p.logf("st", "SmartThings: %v HTTP %d %s", err, code, compact(string(b)))
		return nil
	}
	var r struct {
		Items []struct {
			DeviceID string `json:"deviceId"`
			Label    string `json:"label"`
			Name     string `json:"name"`
			OCF      struct {
				DeviceType string `json:"ocfDeviceType"`
			} `json:"ocf"`
		} `json:"items"`
	}
	json.Unmarshal(b, &r)
	var ids []string
	for _, d := range r.Items {
		tv := strings.Contains(strings.ToLower(d.OCF.DeviceType), "tv") || strings.Contains(strings.ToLower(d.Name+d.Label), "tv")
		p.logf("st", "dispositivo: %s (%s, %s) tele=%v", d.Label, d.Name, d.OCF.DeviceType, tv)
		if tv {
			ids = append(ids, d.DeviceID)
		}
	}
	return ids
}

func (p *Samsung) pollSmartThings(ctx context.Context, ids []string) {
	for _, id := range ids {
		code, b, err := p.get(ctx, "https://api.smartthings.com/v1/devices/"+id+"/status", map[string]string{"Authorization": "Bearer " + p.SmartThing})
		if err != nil || code != 200 {
			p.change("st", "status", fmt.Sprintf("error %v HTTP %d", err, code))
			continue
		}
		var st map[string]map[string]map[string]struct {
			Value any `json:"value"`
		}
		var root struct {
			Components json.RawMessage `json:"components"`
		}
		json.Unmarshal(b, &root)
		json.Unmarshal(root.Components, &st)
		for comp, caps := range st {
			for capName, attrs := range caps {
				for attr, v := range attrs {
					val, _ := json.Marshal(v.Value)
					s := string(val)
					if len(s) > 300 {
						s = s[:300] + "…"
					}
					p.change("st", comp+"/"+capName+"/"+attr, s)
				}
			}
		}
	}
}

// ---- discovery

type samsungTV struct{ host, name, model string }

func (t samsungTV) String() string {
	return strings.TrimSpace(t.name+" "+t.model) + " · " + t.host
}

func findSamsung(ctx context.Context) []samsungTV {
	rs, _ := ssdpSearch(ctx, "ssdp:all", 4*time.Second)
	byHost := map[string]*samsungTV{}
	for _, r := range rs {
		u, err := url.Parse(r.location)
		if err != nil || u.Hostname() == "" {
			continue
		}
		host := u.Hostname()
		samsungish := strings.Contains(strings.ToLower(r.st+r.server), "samsung")
		if !samsungish && byHost[host] == nil {
			// ask the description: some answers do not say Samsung
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.location, nil)
			c := &http.Client{Timeout: 2 * time.Second}
			resp, err := c.Do(req)
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
			resp.Body.Close()
			if !bytes.Contains(bytes.ToLower(b), []byte("samsung")) {
				continue
			}
			var d struct {
				Name  string `xml:"device>friendlyName"`
				Model string `xml:"device>modelName"`
			}
			xml.Unmarshal(b, &d)
			byHost[host] = &samsungTV{host: host, name: d.Name, model: d.Model}
			continue
		}
		if samsungish && byHost[host] == nil {
			byHost[host] = &samsungTV{host: host, name: "Samsung"}
		}
	}
	var out []samsungTV
	for _, t := range byHost {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].host < out[j].host })
	return out
}

type ssdpAnswer struct{ st, location, server string }

func ssdpSearch(ctx context.Context, st string, wait time.Duration) ([]ssdpAnswer, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + st + "\r\n\r\n"
	for range 2 {
		conn.WriteToUDP([]byte(msg), dst)
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetReadDeadline(deadline)
	seen := map[string]bool{}
	var out []ssdpAnswer
	buf := make([]byte, 4096)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		var a ssdpAnswer
		for _, line := range strings.Split(string(buf[:n]), "\r\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			switch strings.ToUpper(strings.TrimSpace(k)) {
			case "ST":
				a.st = strings.TrimSpace(v)
			case "LOCATION":
				a.location = strings.TrimSpace(v)
			case "SERVER":
				a.server = strings.TrimSpace(v)
			}
		}
		if a.location != "" && !seen[a.st+a.location] {
			seen[a.st+a.location] = true
			out = append(out, a)
		}
	}
	return out, nil
}
