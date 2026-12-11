package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// settingSetupDone marks the setup assistant as finished.
const settingSetupDone = "setup_done"

// DefaultPlexURL is a Plex server on this computer.
const DefaultPlexURL = "http://127.0.0.1:32400"

// SetupNeeded is a first run not finished yet: nothing to listen to, no
// Plex, and the assistant never closed.
func (s *Server) SetupNeeded(ctx context.Context) bool {
	s.mu.Lock()
	empty := len(s.Config.Devices) == 0 && s.Config.Plex == nil
	s.mu.Unlock()
	if !empty {
		return false
	}
	done, _ := s.Store.Setting(ctx, store.LocalUserID, settingSetupDone, "")
	return done != "1"
}

// SetupState is what the setup assistant shows.
func (s *Server) SetupState(ctx context.Context) api.SetupState {
	s.mu.Lock()
	cfg := *s.Config
	s.mu.Unlock()
	return s.setupState(ctx, &cfg)
}

func (s *Server) setupState(ctx context.Context, cfg *config.Config) api.SetupState {
	st := api.SetupState{Needed: s.SetupNeeded(ctx), Language: cfg.Language, Region: cfg.Region,
		Country: cfg.Country(), Netflix: cfg.Netflix}
	st.TMDB.Set = cfg.Secret("MISALATV_TMDB_KEY", "TMDB_API_KEY") != ""
	st.TMDB.BuiltIn = identify.DefaultKey != ""

	st.Plex.URL = DefaultPlexURL
	if p := cfg.Plex; p != nil {
		st.Plex.URL = p.URL
		st.Plex.On = cfg.Secret("MISALATV_PLEX_TOKEN", "PLEX_TOKEN") != ""
	}
	st.Plex.Found = plexAnswers(ctx, st.Plex.URL) == nil
	if t, err := auth.Load(cfg.TokenDir(), "plex"); err == nil && t != nil {
		st.Plex.Account = true
	}

	st.Trakt.On = slices.Contains(cfg.Sinks, "trakt")
	if _, err := traktScrobbler(ctx); err == nil {
		st.Trakt.Available, st.Trakt.Via = true, "trakt-scrobbler"
	} else {
		st.Trakt.Note = err.Error()
	}
	st.Simkl.On = slices.Contains(cfg.Sinks, "simkl")
	if _, _, ok := simklFound(cfg); ok {
		st.Simkl.Available, st.Simkl.Via = true, "your Simkl folder"
	}
	st.WatchedPercent = int(100*cfg.WatchedRatio() + 0.5)
	if v, _ := s.Store.Setting(ctx, store.LocalUserID, api.SettingVPN, ""); v == "1" {
		st.VPN = true
	}
	st.Discord.On = cfg.Presence == "on"
	s.mu.Lock()
	st.Discord.Connected = st.Discord.On && s.discord.Connected()
	s.mu.Unlock()
	st.Trakt.Live, st.Simkl.Live = slices.Contains(cfg.Live, "trakt"), slices.Contains(cfg.Live, "simkl")
	// MiSalaTV's own sign-in, which wins over the borrowed ones.
	for _, x := range []struct {
		name string
		sk   *api.SinkSetup
	}{{"trakt", &st.Trakt}, {"simkl", &st.Simkl}} {
		_, err := auth.New(x.name, cfg.Secret)
		x.sk.CanSignIn = err == nil
		if t, _ := auth.Load(cfg.TokenDir(), x.name); t != nil {
			x.sk.Available, x.sk.Own, x.sk.Account, x.sk.Via, x.sk.Note = true, true, t.Account, "MiSalaTV", ""
			x.sk.Reconnect = !t.CanWrite()
		}
	}
	return st
}

// ApplySetup checks a step's answer, saves it, and restarts the server to
// use it. Secrets go to the .env next to the settings file, never into it.
func (s *Server) ApplySetup(ctx context.Context, ch api.SetupChange) (api.SetupState, error) {
	if s.ConfigPath == "" {
		return api.SetupState{}, api.ErrSetup{Msg: "this copy runs without a settings file"}
	}
	envFile := filepath.Join(filepath.Dir(s.ConfigPath), ".env")
	s.mu.Lock()
	cfg := *s.Config
	cfg.Sinks = slices.Clone(cfg.Sinks)
	cfg.EnvFiles = slices.Clone(cfg.EnvFiles)
	s.mu.Unlock()
	restart := false

	if ch.Language != nil {
		l := strings.TrimSpace(*ch.Language)
		if l != "" && !reLang.MatchString(l) {
			return api.SetupState{}, api.ErrSetup{Msg: "a language looks like es-MX or en-US"}
		}
		cfg.Language, restart = l, true
	}
	if ch.Region != nil {
		r := strings.ToUpper(strings.TrimSpace(*ch.Region))
		if r != "" && !reRegion.MatchString(r) {
			return api.SetupState{}, api.ErrSetup{Msg: "a country is two letters, like MX"}
		}
		cfg.Region, restart = r, true
	}
	if ch.TMDBKey != nil {
		key := strings.TrimSpace(*ch.TMDBKey)
		if err := (&identify.TMDB{Key: key, CacheTTL: time.Nanosecond}).Check(ctx); err != nil {
			if errors.Is(err, identify.ErrBadKey) || key == "" {
				return api.SetupState{}, api.ErrSetup{Msg: "TMDB did not accept that key. Copy the \"API Key\" or the \"API Read Access Token\" from themoviedb.org → Settings → API."}
			}
			return api.SetupState{}, api.ErrSetup{Msg: "Could not reach TMDB to check the key: " + err.Error()}
		}
		if err := config.SetEnv(envFile, "MISALATV_TMDB_KEY", key); err != nil {
			return api.SetupState{}, err
		}
		cfg.UseEnvFile(envFile)
		restart = true
	}
	if p := ch.Plex; p != nil {
		if p.Off {
			cfg.Plex = nil
			if err := auth.Remove(cfg.TokenDir(), "plex"); err != nil { // the account too: Disconnect means all of Plex
				return api.SetupState{}, err
			}
			if envFile != "" { // and its server token: a later connect asks for one again
				if b, err := os.ReadFile(envFile); err == nil && strings.Contains(string(b), "MISALATV_PLEX_TOKEN=") {
					if err := config.SetEnv(envFile, "MISALATV_PLEX_TOKEN", ""); err != nil {
						return api.SetupState{}, err
					}
				}
				os.Unsetenv("MISALATV_PLEX_TOKEN")
			}
		} else {
			u := strings.TrimRight(strings.TrimSpace(p.URL), "/")
			if u == "" {
				u = DefaultPlexURL
			}
			if pu, err := url.Parse(u); err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
				return api.SetupState{}, api.ErrSetup{Msg: "the Plex address looks like http://127.0.0.1:32400"}
			}
			if err := plexAnswers(ctx, u); err != nil {
				return api.SetupState{}, api.ErrSetup{Msg: "No Plex server answers at " + u + ". Is Plex Media Server running?"}
			}
			token := strings.TrimSpace(p.Token)
			// a token kept here (or read from this computer's Plex) goes
			// only to the Plex it is for: a new address needs its token
			// typed in, so nobody can send it to a server of their own
			same := cfg.Plex != nil && strings.TrimRight(cfg.Plex.URL, "/") == u
			if token == "" && !same && !(p.Detect && loopbackURL(u)) {
				return api.SetupState{}, api.ErrSetup{Msg: "Paste the Plex token for " + u + " (Plex Web → any item → Get Info → View XML: the X-Plex-Token at the end of the address)."}
			}
			if token == "" && p.Detect {
				token = plexLocalToken()
				if token == "" {
					return api.SetupState{}, api.ErrSetup{Msg: "Found the server, but MiSalaTV cannot read its token on this computer. Paste it instead (Plex Web → any item → Get Info → View XML: the X-Plex-Token at the end of the address)."}
				}
			}
			if token == "" && same {
				token = cfg.Secret("MISALATV_PLEX_TOKEN", "PLEX_TOKEN")
			}
			if err := plexCheckToken(ctx, u, token); err != nil {
				return api.SetupState{}, api.ErrSetup{Msg: err.Error()}
			}
			if err := config.SetEnv(envFile, "MISALATV_PLEX_TOKEN", token); err != nil {
				return api.SetupState{}, err
			}
			cfg.UseEnvFile(envFile)
			if cfg.Plex == nil {
				cfg.Plex = &config.Plex{Account: 1, ImportDays: 7}
			}
			cfg.Plex.URL = u
		}
		restart = true
	}
	if ch.Netflix != nil {
		cfg.Netflix, restart = *ch.Netflix, true
	}
	if ch.Trakt != nil {
		if own, _ := auth.Load(cfg.TokenDir(), "trakt"); *ch.Trakt && own == nil {
			ts, err := traktScrobbler(ctx)
			if err != nil {
				return api.SetupState{}, api.ErrSetup{Msg: "Trakt: " + err.Error()}
			}
			cfg.Trakt = &config.Service{ClientID: ts.clientID, TokenFile: ts.tokenFile}
		}
		cfg.Sinks = withSink(cfg.Sinks, "trakt", *ch.Trakt)
		restart = true
	}
	if ch.Simkl != nil {
		if own, _ := auth.Load(cfg.TokenDir(), "simkl"); *ch.Simkl && own == nil {
			token, env, ok := simklFound(&cfg)
			if !ok {
				return api.SetupState{}, api.ErrSetup{Msg: "Simkl: no token.json and SIMKL_CLIENT_ID found in " + simklDir()}
			}
			cfg.Simkl = &config.Service{TokenFile: token}
			if env != "" {
				cfg.UseEnvFile(env)
			}
		}
		cfg.Sinks = withSink(cfg.Sinks, "simkl", *ch.Simkl)
		restart = true
	}
	for name, on := range map[string]*bool{"trakt": ch.LiveTrakt, "simkl": ch.LiveSimkl} {
		if on != nil {
			cfg.Live = withSink(slices.Clone(cfg.Live), name, *on)
			restart = true
		}
	}
	if d := ch.Discord; d != nil {
		cfg.Presence, restart = "off", true
		if *d {
			cfg.Presence = "on"
		}
	}
	if p := ch.WatchedPercent; p != nil {
		if *p != 80 && *p != 85 && *p != 90 {
			return api.SetupState{}, api.ErrSetup{Msg: "watched at 80, 85 or 90 %"}
		}
		cfg.WatchedPercent, restart = *p, true
	}
	if v := ch.VPN; v != nil { // read on each request: no restart
		val := ""
		if *v {
			val = "1"
		}
		if err := s.Store.SetSetting(ctx, store.LocalUserID, api.SettingVPN, val); err != nil {
			return api.SetupState{}, err
		}
	}
	if len(cfg.Sinks) > 0 {
		cfg.ReadOnly = false
	}

	if err := cfg.Save(s.ConfigPath); err != nil {
		return api.SetupState{}, fmt.Errorf("could not save the settings: %w", err)
	}
	if ch.Done {
		if err := s.Store.SetSetting(ctx, store.LocalUserID, settingSetupDone, "1"); err != nil {
			return api.SetupState{}, err
		}
	}
	s.mu.Lock()
	s.Config = &cfg
	s.mu.Unlock()
	st := s.setupState(ctx, &cfg)
	if restart && s.Restart != nil {
		s.Log.Info("settings changed from the setup assistant: restarting")
		go func() {
			time.Sleep(300 * time.Millisecond) // let the answer reach the dashboard
			s.Restart()
		}()
	}
	return st, nil
}

var (
	reLang   = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)
	reRegion = regexp.MustCompile(`^[A-Z]{2}$`)
	reToken  = regexp.MustCompile(`PlexOnlineToken="([^"]+)"`)
	reHexID  = regexp.MustCompile(`^[0-9a-f]{40,}$`)
)

func withSink(sinks []string, name string, on bool) []string {
	sinks = slices.DeleteFunc(sinks, func(s string) bool { return s == name })
	if on {
		sinks = append(sinks, name)
	}
	return sinks
}

var plexHTTP = &http.Client{Timeout: 4 * time.Second}

// plexAnswers checks that a Plex server answers at u (no token needed).
func plexAnswers(ctx context.Context, u string) error {
	_, err := plexIdentity(ctx, u)
	return err
}

// plexIdentity is the machineIdentifier of the Plex server at u.
func plexIdentity(ctx context.Context, u string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"/identity", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := plexHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("plex: %s", resp.Status)
	}
	var out struct {
		MediaContainer struct {
			MachineIdentifier string `json:"machineIdentifier"`
		} `json:"MediaContainer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.MediaContainer.MachineIdentifier == "" {
		return "", errors.New("plex: not a Plex server")
	}
	return out.MediaContainer.MachineIdentifier, nil
}

func plexCheckToken(ctx context.Context, u, token string) error {
	if token == "" {
		return errors.New("Plex needs your token (Plex Web → any item → Get Info → View XML: the X-Plex-Token at the end of the address)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"/library/sections", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Plex-Token", token)
	req.Header.Set("Accept", "application/json")
	resp, err := plexHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Could not reach Plex: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("Plex did not accept that token")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Plex answered %s", resp.Status)
	}
	return nil
}

// plexLocalToken reads the server owner's token from Plex Media Server's
// own settings on this computer, when MiSalaTV may read them.
func plexLocalToken() string {
	var paths []string
	rel := filepath.Join("Plex Media Server", "Preferences.xml")
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "linux":
		paths = []string{
			filepath.Join("/var/lib/plex", rel),
			filepath.Join("/var/lib/plexmediaserver/Library/Application Support", rel),
			filepath.Join("/var/snap/plexmediaserver/common/Library/Application Support", rel),
			filepath.Join(home, ".local/share/plexmediaserver/Library/Application Support", rel),
		}
	case "darwin":
		paths = []string{filepath.Join(home, "Library/Preferences/com.plexapp.plexmediaserver.plist")}
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if m := reToken.FindSubmatch(b); m != nil {
			return string(m[1])
		}
		// macOS keeps it in a plist: <key>PlexOnlineToken</key><string>…</string>
		if i := strings.Index(string(b), "<key>PlexOnlineToken</key>"); i >= 0 {
			rest := string(b[i:])
			if a := strings.Index(rest, "<string>"); a >= 0 {
				if z := strings.Index(rest[a:], "</string>"); z > 0 {
					return rest[a+len("<string>") : a+z]
				}
			}
		}
	}
	return ""
}

type traktScrobblerInfo struct {
	clientID  string
	tokenFile string
}

var tsCache struct {
	sync.Mutex
	info traktScrobblerInfo
	err  error
	at   time.Time
}

// traktScrobbler finds trakt-scrobbler's sign-in: its public client id and
// its token, asked to trakt-scrobbler itself (from the Python its `trakts`
// command runs on). MiSalaTV borrows them until it has its own sign-in.
func traktScrobbler(ctx context.Context) (traktScrobblerInfo, error) {
	tsCache.Lock()
	defer tsCache.Unlock()
	if !tsCache.at.IsZero() && time.Since(tsCache.at) < 5*time.Minute {
		return tsCache.info, tsCache.err
	}
	tsCache.info, tsCache.err = askTraktScrobbler(ctx)
	tsCache.at = time.Now()
	return tsCache.info, tsCache.err
}

func askTraktScrobbler(ctx context.Context) (traktScrobblerInfo, error) {
	const missing = "trakt-scrobbler is not installed. Install it (pipx install trakt-scrobbler), run `trakts auth` once, then try again"
	trakts := ""
	if p, err := exec.LookPath("trakts"); err == nil {
		trakts = p
	} else if home, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(home, ".local", "bin", "trakts"); fileExists(p) {
			trakts = p
		}
	}
	if trakts == "" {
		return traktScrobblerInfo{}, errors.New(missing)
	}
	b, err := os.ReadFile(trakts)
	if err != nil || !strings.HasPrefix(string(b), "#!") {
		return traktScrobblerInfo{}, errors.New(missing)
	}
	python := strings.TrimSpace(strings.SplitN(string(b[2:]), "\n", 2)[0])
	if strings.ContainsAny(python, " \t") || !fileExists(python) {
		return traktScrobblerInfo{}, errors.New(missing)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	code := "from trakt_scrobbler import trakt_key_holder as k\nfrom trakt_scrobbler.app_dirs import DATA_DIR\nprint('CID=' + k.get_id()); print('DIR=' + str(DATA_DIR))"
	out, err := exec.CommandContext(cctx, python, "-I", "-c", code).Output()
	if err != nil {
		return traktScrobblerInfo{}, errors.New("could not ask trakt-scrobbler for its sign-in")
	}
	var info traktScrobblerInfo
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "CID="); ok {
			info.clientID = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(line, "DIR="); ok {
			info.tokenFile = filepath.Join(strings.TrimSpace(v), "trakt_token.json")
		}
	}
	if !reHexID.MatchString(info.clientID) || info.tokenFile == "" {
		return traktScrobblerInfo{}, errors.New("could not ask trakt-scrobbler for its sign-in")
	}
	if !fileExists(info.tokenFile) {
		return traktScrobblerInfo{}, errors.New("trakt-scrobbler is not signed in yet: run `trakts auth` once, then try again")
	}
	return info, nil
}

func simklDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "simkl"
	}
	return filepath.Join(dir, "simkl")
}

// simklFound is a Simkl sign-in MiSalaTV can use: a token.json and a
// SIMKL_CLIENT_ID (in the environment, an env file, or the folder's .env).
func simklFound(cfg *config.Config) (token, env string, ok bool) {
	dir := simklDir()
	token = filepath.Join(dir, "token.json")
	if cfg.Simkl != nil && cfg.Simkl.TokenFile != "" {
		token = cfg.Simkl.TokenFile
	}
	if !fileExists(token) {
		return "", "", false
	}
	if cfg.Secret("MISALATV_SIMKL_CLIENT_ID", "SIMKL_CLIENT_ID") != "" {
		return token, "", true
	}
	env = filepath.Join(dir, ".env")
	probe := config.Config{EnvFiles: []string{env}}
	if probe.Secret("SIMKL_CLIENT_ID") != "" {
		return token, env, true
	}
	return "", "", false
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// loopbackURL says u is a server on this computer (where the local Plex
// token belongs).
func loopbackURL(u string) bool {
	pu, err := url.Parse(u)
	if err != nil {
		return false
	}
	ip := net.ParseIP(pu.Hostname())
	return pu.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}
