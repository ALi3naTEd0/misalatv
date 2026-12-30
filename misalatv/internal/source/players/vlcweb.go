package players

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// Web is VLC's web interface, for Windows and macOS, where VLC tells the
// system nothing: Preferences → Interface → Main interfaces → Web, with a
// password under Lua.
type Web struct {
	Host     string // 127.0.0.1:8080
	Password string
	HTTP     *http.Client

	name, full string // the last file, and where it is
}

// ErrPassword: VLC answers, with another password.
var ErrPassword = errors.New("VLC refused that password")

// ErrNotVLC: something else answers at that address.
var ErrNotVLC = errors.New("what answers there is not VLC")

type vlcStatus struct {
	State       string  `json:"state"`
	Time        float64 `json:"time"`
	Length      float64 `json:"length"`
	Version     string  `json:"version"`
	Information struct {
		Category map[string]map[string]any `json:"category"`
	} `json:"information"`
}

func (w *Web) get(ctx context.Context, what string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+w.Host+"/requests/"+what, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth("", w.Password)
	hc := w.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 3 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrPassword
	default:
		return fmt.Errorf("%w (%s)", ErrNotVLC, res.Status)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(v); err != nil {
		return ErrNotVLC
	}
	return nil
}

func (w *Web) status(ctx context.Context) (*vlcStatus, error) {
	var st vlcStatus
	if err := w.get(ctx, "status.json", &st); err != nil {
		return nil, err
	}
	if st.State == "" {
		return nil, ErrNotVLC
	}
	return &st, nil
}

// vlcNode is one of VLC's playlist: a folder of them, or a file.
type vlcNode struct {
	URI      string    `json:"uri"`
	Current  string    `json:"current"`
	Children []vlcNode `json:"children"`
}

func (n vlcNode) playing() string {
	if n.Current != "" && n.URI != "" {
		return n.URI
	}
	for _, c := range n.Children {
		if u := c.playing(); u != "" {
			return u
		}
	}
	return ""
}

// path is where the file VLC plays is: its status says only its name, and
// "03.mkv" is known by its folder. "" if VLC does not say.
func (w *Web) path(ctx context.Context) string {
	var list vlcNode
	if w.get(ctx, "playlist.json", &list) != nil {
		return ""
	}
	return fileOf(list.playing())
}

// Check says whether VLC answers with this password.
func (w *Web) Check(ctx context.Context) error { _, err := w.status(ctx); return err }

var (
	reFourCC = regexp.MustCompile(`\((\w{2,4})\)\s*$`) // "H264 - MPEG-4 AVC (part 10) (h264)"
	reSize   = regexp.MustCompile(`^(\d{3,5})x(\d{3,5})$`)
)

// Now is what VLC has open, nil when nothing.
func (w *Web) Now(ctx context.Context) (*Play, error) {
	st, err := w.status(ctx)
	if err != nil || (st.State != "playing" && st.State != "paused") {
		return nil, err
	}
	p := &Play{App: VLC, Paused: st.State == "paused", Pos: seconds(st.Time), Length: seconds(st.Length)}
	for name, c := range st.Information.Category {
		if name == "meta" {
			p.File, _ = c["filename"].(string)
			p.Title, _ = c["title"].(string)
			continue
		}
		// A track. Its labels come in VLC's language; what they hold does not.
		size, codec := "", ""
		for _, v := range c {
			s, _ := v.(string)
			if reSize.MatchString(s) && (size == "" || atoi(strings.SplitN(s, "x", 2)[1]) < atoi(strings.SplitN(size, "x", 2)[1])) {
				size = s // the picture; its buffer is a little taller
			}
			if m := reFourCC.FindStringSubmatch(s); m != nil {
				codec = m[1]
			}
		}
		if p.Video == nil {
			p.Video = &model.Video{}
		}
		if m := reSize.FindStringSubmatch(size); m != nil {
			p.Video.Width, p.Video.Height, p.Video.Codec = atoi(m[1]), atoi(m[2]), codecName(codec)
		} else if a := audioName(codec); codec != "" && knownAudio[a] && p.Video.Audio == "" {
			p.Video.Audio = a
		}
	}
	if p.Video != nil && p.Video.Width == 0 {
		p.Video = nil // no picture: music
	}
	if p.File != "" {
		if p.File != w.name || w.full == "" { // asked once per file: a playlist can be long
			w.name, w.full = p.File, w.path(ctx)
		}
		if strings.HasSuffix(w.full, p.File) {
			p.File = w.full
		}
	} else {
		p.File = p.Title
	}
	if p.File == "" {
		return nil, nil
	}
	return p, nil
}

var knownAudio = map[string]bool{"Dolby Digital+": true, "Dolby Digital": true, "Dolby TrueHD": true, "DTS": true, "AAC": true, "FLAC": true, "OPUS": true}

// HasDesktop says whether the players of a Linux desktop can be asked here.
func HasDesktop() bool { return hasDesktop() }
