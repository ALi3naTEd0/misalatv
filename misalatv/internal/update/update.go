package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const apiURL = "https://api.github.com/repos/ALi3naTEd0/misalatv/releases?per_page=30"

// How a new version gets here.
const (
	HowSelf    = "self"    // MiSalaTV puts it in place
	HowPackage = "package" // installed for the whole computer: by its installer or package
	HowSystem  = "system"  // with the system's updates: apt, dnf or the AUR
	HowDocker  = "docker"  // a new image
	HowStore   = "store"   // the Microsoft Store does it
)

const (
	firstLook = time.Minute // after a start
	lookEvery = 6 * time.Hour
	busyWait  = 5 * time.Minute // something plays: look again
)

// Updater looks for newer releases and puts them in place.
type Updater struct {
	Version  string // this MiSalaTV's
	Packaged bool   // the Microsoft Store's build
	Dir      string // where downloads are kept
	Exe      string // this program; "" = os.Executable
	Log      *slog.Logger
	// Auto: update without being asked. Busy: something plays now.
	Auto func(ctx context.Context) bool
	Busy func(ctx context.Context) bool
	// Restart ends this process and starts the program in its place again.
	Restart func()

	HTTP    *http.Client
	API     string // tests
	BaseURL string // tests

	install func(ctx context.Context, file, version string) error // tests

	how    string
	mu     sync.Mutex
	latest string // the newest release after this version, "" = none
	err    string
	now    chan struct{} // Update now
	soon   chan struct{} // Check found one: its turn comes before the next look
	looked time.Time
	doing  bool
}

// State is what the dashboard shows.
type State struct {
	How     string `json:"how"`
	Latest  string `json:"latest,omitempty"` // a newer release, "" = up to date
	Auto    bool   `json:"auto"`
	Working bool   `json:"working,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Init finds out how this copy was installed. It reports false for one that
// never updates: a hand build, or the engine inside the TV app.
func (u *Updater) Init() bool {
	if !Released(u.Version) || runtime.GOOS == "android" {
		return false
	}
	if u.Exe == "" {
		exe, err := os.Executable()
		if err != nil {
			return false
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		u.Exe = exe
	}
	// a stand-in for GitHub, to try an update from end to end (release.yml)
	if base := strings.TrimRight(os.Getenv("MISALATV_RELEASES"), "/"); base != "" && u.BaseURL == "" {
		u.BaseURL, u.API = base, base+"/releases.json"
	}
	u.now, u.soon = make(chan struct{}, 1), make(chan struct{}, 1)
	u.how = howFor(runtime.GOOS, u.Exe, u.Packaged)
	return true
}

func howFor(goos, exe string, packaged bool) string {
	switch {
	case packaged:
		return HowStore
	case exists("/.dockerenv") || exists("/run/.containerenv"):
		return HowDocker
	case goos == "windows":
		// the installer's own place; the .zip is unpacked anywhere
		if strings.EqualFold(filepath.Dir(exe), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "MiSalaTV")) {
			return HowSelf
		}
		return HowPackage
	case goos == "linux" && strings.HasPrefix(exe, "/usr/bin/") && slices.ContainsFunc(systemUpdates, exists):
		return HowSystem
	case strings.HasPrefix(exe, "/usr/"), !canWrite(filepath.Dir(exe)):
		return HowPackage // a macOS package, or one from before the repository
	}
	return HowSelf
}

// systemUpdates are the signs that the system updates MiSalaTV: our apt or
// dnf repository, which the .deb and the .rpm add, or Arch, where yay and
// paru take it from the AUR.
var systemUpdates = []string{
	"/etc/apt/sources.list.d/misalatv.sources",
	"/etc/yum.repos.d/misalatv.repo",
	"/etc/arch-release",
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func canWrite(dir string) bool {
	f, err := os.CreateTemp(dir, ".misalatv-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// State is what is known now.
func (u *Updater) State(ctx context.Context) State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return State{How: u.how, Latest: u.latest, Auto: u.Auto(ctx), Working: u.doing, Error: u.err}
}

// Now updates without waiting for its time, or for what plays to end.
func (u *Updater) Now() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.how != HowSelf || u.latest == "" {
		return errors.New("nothing to update here")
	}
	if !u.doing {
		u.doing, u.err = true, ""
		select {
		case u.now <- struct{}{}:
		default:
		}
	}
	return nil
}

// Check looks for a release now (About is open), at most once a minute, and
// lets one it finds go in as any other: when nothing plays.
func (u *Updater) Check(ctx context.Context) error {
	u.mu.Lock()
	skip := u.how == HowStore || u.doing || time.Since(u.looked) < time.Minute
	u.mu.Unlock()
	if skip {
		return nil
	}
	found, err := u.refresh(ctx)
	if err != nil {
		return err
	}
	if found {
		select {
		case u.soon <- struct{}{}:
		default:
		}
	}
	return nil
}

// refresh reads the newest release; it reports whether it is one not known
// before.
func (u *Updater) refresh(ctx context.Context) (bool, error) {
	v, err := u.look(ctx)
	if err != nil {
		u.Log.Info("could not look for a newer misala.tv", "err", err)
		return false, errors.New("could not look for a new version")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.looked = time.Now()
	fresh := v != u.latest && v != ""
	if v != u.latest {
		u.err = ""
		if v != "" {
			u.Log.Info("a newer misala.tv is out", "version", v, "has", u.Version, "how", u.how)
		}
	}
	u.latest = v
	return fresh, nil
}

// Run looks for releases until ctx ends.
func (u *Updater) Run(ctx context.Context) {
	if u.how == HowStore {
		return
	}
	wait := firstLook
	for {
		asked := false
		select {
		case <-ctx.Done():
			return
		case <-u.now:
			asked = true
		case <-u.soon:
		case <-time.After(wait):
		}
		wait = u.step(ctx, asked)
	}
}

// step looks for a release and, when it is its time, puts it in place; how
// long to wait before the next one.
func (u *Updater) step(ctx context.Context, asked bool) time.Duration {
	if !asked {
		if _, err := u.refresh(ctx); err != nil {
			return lookEvery
		}
	}
	u.mu.Lock()
	v := u.latest
	u.mu.Unlock()
	if v == "" || u.how != HowSelf {
		return lookEvery
	}
	if !asked {
		// by itself, each version is tried once: one that does not take
		// would otherwise stop MiSalaTV again and again
		if !u.Auto(ctx) || u.tried() == v {
			return lookEvery
		}
		if u.Busy(ctx) {
			return busyWait
		}
	}
	u.mu.Lock()
	u.doing, u.err = true, ""
	u.mu.Unlock()
	err := u.put(ctx, v)
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.doing = false
		u.err = "Could not update: " + err.Error()
		u.Log.Warn("could not update misala.tv", "version", v, "err", err)
	}
	return lookEvery
}

func (u *Updater) triedFile() string { return filepath.Join(u.Dir, "tried") }

func (u *Updater) tried() string {
	b, _ := os.ReadFile(u.triedFile())
	return strings.TrimSpace(string(b))
}

func (u *Updater) client(d time.Duration) *http.Client {
	if u.HTTP != nil {
		return u.HTTP
	}
	return &http.Client{Timeout: d}
}

// look is the newest release after this version, "" when there is none. A
// beta gets the next beta; a finished version only finished ones.
func (u *Updater) look(ctx context.Context) (string, error) {
	url := u.API
	if url == "" {
		url = apiURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MiSalaTV")
	resp, err := u.client(30 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub said %s", resp.Status)
	}
	var rels []struct {
		Tag    string `json:"tag_name"`
		Draft  bool   `json:"draft"`
		Assets []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rels); err != nil {
		return "", err
	}
	best := u.Version
	for _, r := range rels {
		v, ok := strings.CutPrefix(r.Tag, "v")
		if !ok || r.Draft || !Released(v) || !Newer(best, v) ||
			(strings.Contains(v, "-") && !strings.Contains(u.Version, "-")) {
			continue
		}
		has := map[string]bool{}
		for _, a := range r.Assets {
			has[a.Name] = true
		}
		if has["checksums.txt"] && (u.how != HowSelf || has[asset(v)]) {
			best = v
		}
	}
	if best == u.Version {
		return "", nil
	}
	return best, nil
}

// asset is the release's file for this system.
func asset(v string) string {
	if runtime.GOOS == "windows" {
		return "misalatv_" + v + "_windows_setup.exe"
	}
	return "misalatv_" + v + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
}

func (u *Updater) put(ctx context.Context, v string) error {
	file, err := Fetch(ctx, u.client(10*time.Minute), u.BaseURL, v, asset(v), u.Dir)
	if err != nil {
		return err
	}
	// a download that failed is tried again; an install, once
	if err := os.WriteFile(u.triedFile(), []byte(v), 0o600); err != nil {
		return err
	}
	u.Log.Info("updating misala.tv", "from", u.Version, "to", v)
	if u.install != nil {
		return u.install(ctx, file, v)
	}
	if runtime.GOOS == "windows" {
		// It stops this MiSalaTV, replaces it and starts the new one, so
		// still being here when it ends means it did not work.
		cmd := exec.Command(file, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
		if err := cmd.Start(); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			return fmt.Errorf("the installer did not replace this version (%v)", err)
		}
	}
	defer os.Remove(file)
	if err := replace(ctx, file, u.Exe, v); err != nil {
		return err
	}
	u.Restart()
	return nil
}

// replace puts the program in the archive in exe's place, once it runs here
// and says it is version v.
func replace(ctx context.Context, archive, exe, v string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return fmt.Errorf("no misalatv in %s: %w", filepath.Base(archive), err)
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == "misalatv" {
			break
		}
	}
	tmp := exe + ".new" // next to it: the rename is then one step
	defer os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, tr); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	said, err := exec.CommandContext(rctx, tmp, "version").Output()
	if err != nil {
		return fmt.Errorf("the new version does not run here: %w", err)
	}
	if got := strings.TrimSpace(strings.TrimPrefix(string(said), "misalatv")); got != v {
		return fmt.Errorf("the new version says it is %q", got)
	}
	return os.Rename(tmp, exe)
}

// Clean removes what an update left behind, on a start.
func (u *Updater) Clean() {
	old, _ := filepath.Glob(filepath.Join(u.Dir, "misalatv_*"))
	for _, f := range old {
		os.Remove(f)
	}
}
