package players

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// bus is a connection to the desktop's D-Bus: as much of the protocol as
// asking the players takes (call a method with strings, read the answer).
type bus struct {
	c      net.Conn
	r      *bufio.Reader
	serial uint32
}

func busAddress() string {
	for _, a := range strings.Split(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), ";") {
		kv, ok := strings.CutPrefix(a, "unix:")
		if !ok {
			continue
		}
		for _, p := range strings.Split(kv, ",") {
			k, v, _ := strings.Cut(p, "=")
			if v, err := url.PathUnescape(v); err == nil {
				switch k {
				case "path":
					return v
				case "abstract":
					return "@" + v
				}
			}
		}
	}
	return fmt.Sprintf("/run/user/%d/bus", os.Getuid())
}

// hasDesktop says whether there is a desktop to ask here.
func hasDesktop() bool {
	b, err := dialBus()
	if err != nil {
		return false
	}
	b.close()
	return true
}

func dialBus() (*bus, error) {
	c, err := net.DialTimeout("unix", busAddress(), 2*time.Second)
	if err != nil {
		return nil, err
	}
	b := &bus{c: c, r: bufio.NewReader(c)}
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "\x00AUTH EXTERNAL %s\r\n", hex.EncodeToString([]byte(strconv.Itoa(os.Getuid()))))
	line, err := b.r.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "OK") {
		c.Close()
		return nil, errors.New("the desktop's bus refused the connection")
	}
	io.WriteString(c, "BEGIN\r\n")
	if _, err := b.call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "Hello"); err != nil {
		c.Close()
		return nil, err
	}
	return b, nil
}

func (b *bus) close() { b.c.Close() }

// errRefused is a player's own error; the connection is fine.
type errRefused string

func (e errRefused) Error() string { return string(e) }

type writer struct{ b []byte }

func (w *writer) pad(n int) {
	for len(w.b)%n != 0 {
		w.b = append(w.b, 0)
	}
}
func (w *writer) u32(v uint32) { w.pad(4); w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) str(s string) { w.u32(uint32(len(s))); w.b = append(append(w.b, s...), 0) }
func (w *writer) sig(s string) { w.b = append(append(append(w.b, byte(len(s))), s...), 0) }

// call calls a method whose arguments are all strings.
func (b *bus) call(dest, path, iface, method string, args ...string) ([]any, error) {
	var body writer
	for _, a := range args {
		body.str(a)
	}
	b.serial++
	w := &writer{b: []byte{'l', 1, 0, 1}}
	w.u32(uint32(len(body.b)))
	w.u32(b.serial)
	at := len(w.b)
	w.u32(0) // the fields' length, below
	start := len(w.b)
	field := func(code byte, sig, v string) {
		w.pad(8)
		w.b = append(w.b, code)
		w.sig(sig)
		if sig == "g" {
			w.sig(v)
		} else {
			w.str(v)
		}
	}
	field(1, "o", path)
	field(2, "s", iface)
	field(3, "s", method)
	field(6, "s", dest)
	if len(args) > 0 {
		field(8, "g", strings.Repeat("s", len(args)))
	}
	binary.LittleEndian.PutUint32(w.b[at:], uint32(len(w.b)-start))
	w.pad(8)
	_ = b.c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := b.c.Write(append(w.b, body.b...)); err != nil {
		return nil, err
	}
	for {
		kind, reply, vals, err := b.read()
		if err != nil {
			return nil, err
		}
		if reply != b.serial {
			continue // a signal, or a late answer
		}
		if kind == 3 {
			msg := "refused"
			if len(vals) > 0 {
				msg = fmt.Sprint(vals[0])
			}
			return nil, errRefused(msg)
		}
		return vals, nil
	}
}

func (b *bus) read() (kind byte, reply uint32, vals []any, err error) {
	head := make([]byte, 16)
	if _, err = io.ReadFull(b.r, head); err != nil {
		return
	}
	var o binary.ByteOrder = binary.LittleEndian
	if head[0] == 'B' {
		o = binary.BigEndian
	}
	bodyLen, fields := o.Uint32(head[4:]), o.Uint32(head[12:])
	if bodyLen > 8<<20 || fields > 1<<20 {
		return 0, 0, nil, errors.New("dbus: a message too long")
	}
	rest := make([]byte, (int(fields)+7)/8*8+int(bodyLen))
	if _, err = io.ReadFull(b.r, rest); err != nil {
		return
	}
	d := &reader{b: append(head, rest...), o: o, at: 12}
	hs, err := d.value("a(yv)")
	if err != nil {
		return
	}
	sig := ""
	for _, h := range hs.([]any) {
		f := h.([]any)
		switch f[0].(byte) {
		case 5:
			reply, _ = f[1].(uint32)
		case 8:
			sig, _ = f[1].(string)
		}
	}
	d.pad(8)
	body := &reader{b: d.b[min(d.at, len(d.b)):], o: o}
	for sig != "" {
		one, n := first(sig)
		if n == 0 {
			return head[1], reply, vals, errors.New("dbus: bad signature")
		}
		v, err := body.value(one)
		if err != nil {
			return head[1], reply, vals, err
		}
		vals, sig = append(vals, v), sig[n:]
	}
	return head[1], reply, vals, nil
}

// first is a signature's first whole type, and its length; 0 if it is bad.
func first(sig string) (string, int) {
	if sig == "" {
		return "", 0
	}
	switch sig[0] {
	case 'a':
		_, n := first(sig[1:])
		if n == 0 {
			return "", 0
		}
		return sig[:n+1], n + 1
	case '(', '{':
		depth := 0
		for i, c := range sig {
			switch c {
			case '(', '{':
				depth++
			case ')', '}':
				if depth--; depth == 0 {
					return sig[:i+1], i + 1
				}
			}
		}
		return "", 0
	}
	return sig[:1], 1
}

type reader struct {
	b     []byte
	o     binary.ByteOrder
	at    int
	depth int
}

var errShort = errors.New("dbus: a message cut short")

func (r *reader) pad(n int) { r.at = (r.at + n - 1) / n * n }

func (r *reader) take(n int) ([]byte, error) {
	if n < 0 || r.at+n > len(r.b) {
		return nil, errShort
	}
	v := r.b[r.at : r.at+n]
	r.at += n
	return v, nil
}

func (r *reader) num(size int) (uint64, error) {
	r.pad(size)
	v, err := r.take(size)
	if err != nil {
		return 0, err
	}
	switch size {
	case 1:
		return uint64(v[0]), nil
	case 2:
		return uint64(r.o.Uint16(v)), nil
	case 4:
		return uint64(r.o.Uint32(v)), nil
	}
	return r.o.Uint64(v), nil
}

// value reads one value: dictionaries as map[string]any, structs and arrays
// as []any, variants as what they hold.
func (r *reader) value(sig string) (any, error) {
	if r.depth++; r.depth > 32 {
		return nil, errors.New("dbus: nested too deep")
	}
	defer func() { r.depth-- }()
	if sig == "" {
		return nil, errShort
	}
	switch sig[0] {
	case 'y':
		v, err := r.num(1)
		return byte(v), err
	case 'b':
		v, err := r.num(4)
		return v != 0, err
	case 'n':
		v, err := r.num(2)
		return int64(int16(v)), err
	case 'q':
		v, err := r.num(2)
		return int64(v), err
	case 'i':
		v, err := r.num(4)
		return int64(int32(v)), err
	case 'u', 'h':
		v, err := r.num(4)
		return uint32(v), err
	case 'x', 't':
		v, err := r.num(8)
		return int64(v), err
	case 'd':
		v, err := r.num(8)
		return v, err // not needed: the players give whole microseconds
	case 's', 'o':
		n, err := r.num(4)
		if err != nil || n > uint64(len(r.b)) {
			return nil, errShort
		}
		v, err := r.take(int(n) + 1)
		if err != nil {
			return nil, err
		}
		return string(v[:n]), nil
	case 'g':
		n, err := r.num(1)
		if err != nil {
			return nil, err
		}
		v, err := r.take(int(n) + 1)
		if err != nil {
			return nil, err
		}
		return string(v[:n]), nil
	case 'v':
		s, err := r.value("g")
		if err != nil {
			return nil, err
		}
		one, n := first(s.(string))
		if n == 0 || n != len(s.(string)) {
			return nil, errors.New("dbus: bad variant")
		}
		return r.value(one)
	case '(', '{':
		r.pad(8)
		var out []any
		for in := sig[1 : len(sig)-1]; in != ""; {
			one, n := first(in)
			if n == 0 {
				return nil, errors.New("dbus: bad signature")
			}
			v, err := r.value(one)
			if err != nil {
				return nil, err
			}
			out, in = append(out, v), in[n:]
		}
		return out, nil
	case 'a':
		n, err := r.num(4)
		if err != nil {
			return nil, err
		}
		el := sig[1:]
		if strings.ContainsRune("({xtd", rune(el[0])) {
			r.pad(8)
		}
		end := r.at + int(n)
		if end > len(r.b) {
			return nil, errShort
		}
		dict, list := map[string]any{}, []any{}
		for r.at < end {
			was := r.at
			v, err := r.value(el)
			if err != nil {
				return nil, err
			}
			if r.at == was {
				return nil, errShort
			}
			if kv, ok := v.([]any); ok && el[0] == '{' && len(kv) == 2 {
				dict[fmt.Sprint(kv[0])] = kv[1]
			} else {
				list = append(list, v)
			}
		}
		if el[0] == '{' {
			return dict, nil
		}
		return list, nil
	}
	return nil, fmt.Errorf("dbus: type %q", sig[:1])
}

const mprisName = "org.mpris.MediaPlayer2."

// desktopPlayers are the video players read by MPRIS, by a piece of their
// name on the bus. Browsers and music players speak it too: they are not
// here, so they are never read.
var desktopPlayers = []struct {
	match string
	app   model.App
}{
	{"vlc", VLC},
	{"celluloid", model.App{ID: "player.celluloid", Name: "Celluloid"}},
	{"gnomempv", model.App{ID: "player.celluloid", Name: "Celluloid"}},
	{"mpv", MPV},
	{"haruna", model.App{ID: "player.haruna", Name: "Haruna"}},
	{"smplayer", model.App{ID: "player.smplayer", Name: "SMPlayer"}},
	{"totem", model.App{ID: "player.totem", Name: "GNOME Videos"}},
	{"showtime", model.App{ID: "player.showtime", Name: "GNOME Video Player"}},
	{"dragon", model.App{ID: "player.dragon", Name: "Dragon Player"}},
	{"clapper", model.App{ID: "player.clapper", Name: "Clapper"}},
	{"parole", model.App{ID: "player.parole", Name: "Parole"}},
	{"mpc-qt", model.App{ID: "player.mpcqt", Name: "MPC-QT"}},
	{"mediaplayerclassicqute", model.App{ID: "player.mpcqt", Name: "MPC-QT"}},
}

func desktopPlayer(name string) (model.App, bool) {
	name = strings.ToLower(strings.TrimPrefix(name, mprisName))
	name, _, _ = strings.Cut(name, ".instance")
	for _, p := range desktopPlayers {
		if strings.Contains(name, p.match) {
			return p.app, true
		}
	}
	return model.App{}, false
}

// mpris is what the desktop's players have open.
func (s *Source) mpris(context.Context) []Play {
	if s.bus == nil {
		b, err := dialBus()
		if err != nil {
			return nil // no desktop session now: asked again next time
		}
		s.bus = b
	}
	names, err := s.bus.call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "ListNames")
	if err != nil || len(names) == 0 {
		s.closeBus()
		return nil
	}
	list, _ := names[0].([]any)
	var out []Play
	for _, n := range list {
		name, _ := n.(string)
		if !strings.HasPrefix(name, mprisName) {
			continue
		}
		app, ok := desktopPlayer(name)
		if !ok {
			continue
		}
		got, err := s.bus.call(name, "/org/mpris/MediaPlayer2", "org.freedesktop.DBus.Properties", "GetAll", "org.mpris.MediaPlayer2.Player")
		var refused errRefused
		if errors.As(err, &refused) {
			continue
		}
		if err != nil {
			s.closeBus()
			return out
		}
		if len(got) > 0 {
			if props, _ := got[0].(map[string]any); props != nil {
				if p, ok := fromMPRIS(app, props); ok {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func fromMPRIS(app model.App, props map[string]any) (Play, bool) {
	status, _ := props["PlaybackStatus"].(string)
	meta, _ := props["Metadata"].(map[string]any)
	if (status != "Playing" && status != "Paused") || meta == nil {
		return Play{}, false
	}
	micros := func(v any) time.Duration {
		n, _ := v.(int64)
		return time.Duration(max(n, 0)) * time.Microsecond
	}
	p := Play{App: app, Paused: status == "Paused", Pos: micros(props["Position"]), Length: micros(meta["mpris:length"])}
	p.Title, _ = meta["xesam:title"].(string)
	address, _ := meta["xesam:url"].(string)
	if p.File = fileOf(address); p.File == "" {
		p.File = p.Title // a player that gives only the name
	}
	return p, p.File != ""
}
