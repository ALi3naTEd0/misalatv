// Package config reads MiSalaTV's settings file (TOML). Secrets never live
// in it: the TMDB key and the Plex token come from the environment
// (MISALATV_TMDB_KEY / MISALATV_PLEX_TOKEN, or tvpresence's TMDB_API_KEY /
// PLEX_TOKEN), so the file can be shared or committed.
package config

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Device is one TV or box to listen to.
type Device struct {
	Kind    string `toml:"kind"`     // androidtv, local (the TV MiSalaTV runs on, from its app), browser (the extension; Host is its id), jellyfin (Host is its URL, ID its user), kodi or player (the video players of this computer)
	Name    string `toml:"name"`     // shown in the dashboard; also the device's identity in the database
	Host    string `toml:"host"`     // IP or name; androidtv may add :port
	KeyFile string `toml:"key_file"` // pairing key (adb private key)
	// ID is the device's hardware identity (Android serial), learnt
	// on connecting: with it MiSalaTV finds the device again when the router
	// gives it a new address, and saves that address here.
	ID string `toml:"id,omitempty"`
	// Test keeps what plays here apart from your own (someone else's TV you
	// are trying out): recorded and identified in a separate profile, out
	// of your history and stats, and never sent to Trakt, Simkl or Discord.
	Test bool `toml:"test,omitempty"`
}

// Plex is the Plex server to import from.
type Plex struct {
	URL        string `toml:"url"`
	Account    int    `toml:"account"`     // 1 = the server owner
	User       string `toml:"user"`        // optional account name (shared servers)
	DB         string `toml:"db"`          // Plex's library database; "" = the OS default when readable
	ImportDays int    `toml:"import_days"` // look-back on the first import
}

// Reads says whether this version reads a kind of device ([[device]]'s kind).
func Reads(kind string) bool {
	switch kind {
	case "androidtv", "tvapp", "phoneapp", "local", "browser", "jellyfin", "emby", "kodi", "player":
		return true
	}
	return false
}

// Config is the whole file.
type Config struct {
	DB      string   `toml:"db"` // MiSalaTV's database; "" = the default
	Devices []Device `toml:"device"`
	// Dropped names the devices left out on loading, of a kind this version
	// does not read; the server says so once.
	Dropped  []string `toml:"-"`
	Plex     *Plex    `toml:"plex"`
	Language string   `toml:"language"` // TMDB language, e.g. "es-MX"
	// Region is your country (ISO 3166-1, "MX"), for where titles stream;
	// "" = the country in Language ("es-MX" → MX), else the time zone's.
	Region string `toml:"region"`
	// Sinks are the services identified titles are sent to ("trakt",
	// "simkl"). Empty: MiSalaTV only records (the parallel run).
	Sinks []string `toml:"sinks"`
	// EnvFiles are extra KEY=value files read for secrets when the
	// environment does not have them (tvpresence's .env works).
	EnvFiles []string `toml:"env_files"`
	// CloudURL is misala.tv's API, for linking this MiSalaTV to an account;
	// "" = the published one.
	CloudURL string `toml:"cloud_url,omitempty"`
	// Netflix identifies Netflix sessions from your account's viewing
	// activity, with the Netflix session of a browser on this computer.
	Netflix bool `toml:"netflix"`
	// ReadOnly: destinations are only checked, never written to (the
	// parallel run, while tvpresence still sends).
	ReadOnly bool `toml:"read_only"`
	// TestMode shows the per-device "Test mode" switch in Settings, for
	// trying a new device or app (an Apple TV, a friend's TV) apart from
	// your history. Off, it shows only while a device is in test mode.
	TestMode bool `toml:"test_mode,omitempty"`
	// Simkl is your Simkl folder's sign-in, used until you connect Simkl in
	// MiSalaTV. The client ID is a public API key; the token stays in its file.
	Simkl *Service `toml:"simkl"`
	// Live are the destinations that follow playback as it happens
	// (scrobble: "watching now" on your profile); the others get each title
	// when you finish it. Either way it reaches your history once.
	Live []string `toml:"live"`
	// WatchedPercent is how much of the runtime counts as watched: 80
	// (Trakt's and Simkl's own rule, the default), 85 or 90 (Plex's default).
	WatchedPercent int `toml:"watched_percent"`
	// Presence shows what you watch as your Discord status: "on", "off"
	// (default), or "dry-run" (log it only, while tvpresence owns it).
	Presence string `toml:"presence"`
	// DiscordClientID is the Discord application shown ("Watching …");
	// "" = MiSalaTV's own, built in.
	DiscordClientID string `toml:"discord_client_id"`
	// Listen is where the dashboard and its API are served; "" =
	// 127.0.0.1:7791 (this computer only), "off" = not served.
	Listen string `toml:"listen"`
	// AllowedHosts are more names the dashboard answers to, besides
	// localhost, IP addresses, this computer's name and Tailscale's
	// *.ts.net (like "misalatv.home.lan"); see server.hostGuard.
	AllowedHosts []string `toml:"allowed_hosts"`

	// Dir is the settings file's folder (not saved): MiSalaTV's own
	// sign-ins live in its tokens folder.
	Dir string `toml:"-"`
}

// WatchedRatio is WatchedPercent as a share: 0.8 unless set to 50–100.
func (c *Config) WatchedRatio() float64 {
	if c.WatchedPercent < 50 || c.WatchedPercent > 100 {
		return 0.8
	}
	return float64(c.WatchedPercent) / 100
}

// TokenDir is where MiSalaTV keeps its own sign-ins: next to the settings,
// or the user's config folder when there is no settings file.
func (c *Config) TokenDir() string {
	if c.Dir != "" {
		return c.Dir
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "misalatv")
	}
	return ""
}

// DefaultListen is the dashboard's address when the settings name none.
const DefaultListen = "127.0.0.1:7791"

// Service is a destination's credentials.
type Service struct {
	ClientID  string `toml:"client_id"`  // "" = MISALATV_<NAME>_CLIENT_ID, or SIMKL_CLIENT_ID in env files
	TokenFile string `toml:"token_file"` // JSON with access_token (and expires_at / created_at+expires_in)
	// RenewCommand is run when the token has expired, so the app that owns
	// it renews it (a refresh token is single-use; only one app may spend it).
	RenewCommand []string `toml:"renew_command"`
}

// Load reads a settings file.
func Load(path string) (*Config, error) {
	var c Config
	if _, err := toml.DecodeFile(path, &c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	c.Dir = filepath.Dir(path)
	var kept []Device
	for i := range c.Devices {
		d := &c.Devices[i]
		d.KeyFile = Expand(d.KeyFile)
		if !Reads(d.Kind) {
			// from an older or a newer version: the device is left out, and
			// its sessions stay in the history
			c.Dropped = append(c.Dropped, fmt.Sprintf("%s (%s)", d.Name, d.Kind))
			continue
		}
		if d.Kind == "local" && d.Host == "" {
			d.Host = "this-tv" // the TV MiSalaTV runs on (0.0.1 saved it without one)
		}
		if d.Host == "" || d.Name == "" {
			return nil, fmt.Errorf("config: every device needs a name and a host")
		}
		kept = append(kept, *d)
	}
	c.Devices = kept
	for i, f := range c.EnvFiles {
		c.EnvFiles[i] = Expand(f)
	}
	c.DB = Expand(c.DB)
	for _, s := range []*Service{c.Simkl} {
		if s != nil {
			s.TokenFile = Expand(s.TokenFile)
		}
	}
	if c.Plex != nil {
		c.Plex.DB = Expand(c.Plex.DB)
		if c.Plex.Account == 0 {
			c.Plex.Account = 1
		}
		if c.Plex.ImportDays == 0 {
			c.Plex.ImportDays = 7
		}
	}
	return &c, nil
}

// Save writes a settings file, creating its folder.
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var b bytes.Buffer
	fmt.Fprintln(&b, "# misala.tv settings. Secrets (TMDB key, Plex token) come from the environment or env_files.")
	if err := toml.NewEncoder(&b).Encode(c); err != nil {
		return err
	}
	return writeWhole(path, b.Bytes())
}

// writeWhole replaces the file at path in one step, for its owner only: a
// power cut or a full disk halfway leaves the old settings, never half of
// the new ones. A link (settings kept in a dotfiles folder) stays a link.
func writeWhole(path string, b []byte) error {
	if to, err := filepath.EvalSymlinks(path); err == nil {
		path = to
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already when all went well
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Expand turns a leading ~ into the home folder.
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return fromLegacy(p)
}

// Secret returns the first of names set in the environment, else in the
// env files.
func (c *Config) Secret(names ...string) string {
	names = envNames(names)
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	for _, f := range c.EnvFiles {
		vals := readEnv(f)
		for _, n := range names {
			if v := vals[n]; v != "" {
				return v
			}
		}
	}
	return ""
}

func readEnv(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out
}

// FromTvpresence builds MiSalaTV settings from a tvpresence config.toml:
// the same TV, box and keys (no new pairing), Plex on this machine, and
// tvpresence's env files for the secrets. Nothing is sent anywhere (no
// sinks) until you add them.
func FromTvpresence(path string) (*Config, error) {
	var old struct {
		TVHost    string `toml:"tv_host"`
		ClientID  string `toml:"client_id"`
		AndroidTV struct {
			Host string `toml:"host"`
			Port int    `toml:"port"`
		} `toml:"androidtv"`
		History struct {
			EnvFiles []string `toml:"env_files"`
			PlexURL  string   `toml:"plex_url"`
			PlexAcct int      `toml:"plex_account_id"`
			PlexUser string   `toml:"plex_user"`
			PlexDB   string   `toml:"plex_db"`
			PlexDays int      `toml:"plex_import_days"`
			TMDBLang string   `toml:"tmdb_language"`
			Plex     *bool    `toml:"plex"`
		} `toml:"history"`
	}
	if _, err := toml.DecodeFile(path, &old); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	dir := filepath.Dir(path)
	c := &Config{EnvFiles: old.History.EnvFiles, Language: old.History.TMDBLang}
	if h := old.AndroidTV.Host; h != "" {
		if old.AndroidTV.Port != 0 && old.AndroidTV.Port != 5555 {
			h = fmt.Sprintf("%s:%d", h, old.AndroidTV.Port)
		}
		c.Devices = append(c.Devices, Device{Kind: "androidtv", Name: "Android TV", Host: h, KeyFile: filepath.Join(dir, "adbkey")})
	}
	c.EnvFiles = append(c.EnvFiles, filepath.Join(dir, ".env"))
	url := old.History.PlexURL
	if url == "" {
		url = "http://127.0.0.1:32400"
	}
	c.Plex = &Plex{URL: url, Account: max(old.History.PlexAcct, 1), User: old.History.PlexUser,
		DB: old.History.PlexDB, ImportDays: max(old.History.PlexDays, 7)}
	if len(c.Devices) == 0 {
		return nil, errors.New("config: no TV or box in " + path)
	}
	// The parallel run: check against Trakt and Simkl, never write
	// (tvpresence still sends), with the credentials it already uses.
	home, _ := os.UserHomeDir()
	c.ReadOnly = true
	c.Presence, c.DiscordClientID = "dry-run", old.ClientID // tvpresence still shows your status
	c.Sinks = []string{"trakt", "simkl"}
	c.Simkl = &Service{TokenFile: filepath.Join(home, ".config", "simkl", "token.json")}
	c.EnvFiles = append(c.EnvFiles, filepath.Join(home, ".config", "simkl", ".env"))
	return c, nil
}

// Country is Region, or the country part of Language ("es-MX" → "MX").
func (c *Config) Country() string {
	if c.Region != "" {
		return strings.ToUpper(c.Region)
	}
	if i := strings.LastIndex(c.Language, "-"); i > 0 && len(c.Language)-i == 3 {
		return strings.ToUpper(c.Language[i+1:])
	}
	// the computer's time zone: America/Merida → MX (the language is a poor
	// guide: many systems in Mexico run in English)
	return zoneCountry()
}

// zoneCountry is the country of the computer's time zone, from the system's
// zone.tab (Linux, macOS); "" when it cannot tell.
func zoneCountry() string {
	zone := os.Getenv("TZ")
	if zone == "" {
		if l, err := os.Readlink("/etc/localtime"); err == nil {
			if i := strings.Index(l, "zoneinfo/"); i >= 0 {
				zone = l[i+len("zoneinfo/"):]
			}
		}
	}
	zone = strings.TrimPrefix(zone, ":")
	if zone == "" {
		return ""
	}
	tabs := [][]byte{}
	for _, tab := range systemZoneTabs {
		if b, err := os.ReadFile(tab); err == nil {
			tabs = append(tabs, b)
		}
	}
	// the copy inside the program: Android and Windows have no zone.tab
	tabs = append(tabs, zoneTab)
	for _, b := range tabs {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Split(line, "\t")
			if len(f) >= 3 && f[2] == zone && len(f[0]) == 2 {
				return f[0]
			}
		}
	}
	return ""
}

// systemZoneTabs are where Linux and macOS keep zone.tab.
var systemZoneTabs = []string{"/usr/share/zoneinfo/zone.tab", "/usr/share/zoneinfo/zone1970.tab"}

// zoneTab is tzdb's zone.tab (public domain): time zone → country.
//
//go:embed zone.tab
var zoneTab []byte

// Default is the settings of a first run, before the setup assistant:
// nothing to listen to yet, the dashboard on this computer, Discord on.
func Default() *Config {
	return &Config{Presence: "on"}
}

// LoadOrDefault reads path, or returns Default when it does not exist yet
// (found is false then: a first run).
func LoadOrDefault(path string) (c *Config, found bool, err error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		c = Default()
		c.Dir = filepath.Dir(path)
		return c, false, nil
	}
	c, err = Load(path)
	return c, err == nil, err
}

// SetEnv writes KEY=value into an env file (mode 600), replacing the key's
// line when it is there and keeping every other line.
func SetEnv(path, key, value string) error {
	if strings.ContainsAny(value, "\n\r") || !reEnvKey.MatchString(key) {
		return errors.New("invalid value")
	}
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	line, done := key+"="+value, false
	for i, l := range lines {
		if k, _, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.TrimSpace(strings.TrimPrefix(k, "export ")) == key {
			lines[i], done = line, true
		}
	}
	if !done {
		lines = append(lines, line)
	}
	if len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeWhole(path, []byte(strings.Join(lines, "\n")+"\n"))
}

var reEnvKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// UseEnvFile adds path to the env files read for secrets, once.
func (c *Config) UseEnvFile(path string) {
	for _, f := range c.EnvFiles {
		if Expand(f) == path {
			return
		}
	}
	c.EnvFiles = append(c.EnvFiles, path)
}
