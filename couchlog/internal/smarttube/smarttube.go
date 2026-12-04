// Package smarttube installs SmartTube on an Android TV box over ADB: the
// only way to remove YouTube's pre-rolls, because they arrive inside the
// video and no DNS answer reaches them.
//
// It downloads the official APK from the project's GitHub release, pushes it
// to /data/local/tmp and runs `pm install`. Nothing is installed without the
// dashboard's explicit button.
package smarttube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/source/androidtv"
)

// Repo is where the APK comes from; the dashboard links to it.
const Repo = "https://github.com/yuliskov/SmartTube"

const releaseURL = "https://api.github.com/repos/yuliskov/SmartTube/releases/latest"

// Packages are the ids SmartTube uses (stable and beta).
var Packages = []string{"app.smarttube", "org.smarttube.beta"}

// Status is what the dashboard shows for one box.
type Status struct {
	Installed  bool   `json:"installed"`
	Package    string `json:"package,omitempty"`
	Version    string `json:"version,omitempty"`
	Latest     string `json:"latest,omitempty"`      // the release tag ("32.80s")
	LatestName string `json:"latest_name,omitempty"` // as a person reads it ("32.80 Stable")
	Update     bool   `json:"update,omitempty"`      // installed, and a newer stable is out
	ABI        string `json:"abi,omitempty"`
	Asset      string `json:"asset,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Source     string `json:"source"`
	Error      string `json:"error,omitempty"`
}

// Check asks the box what it has and GitHub what the latest release is. It
// needs the box awake; a box that does not answer comes back with Error set.
func Check(ctx context.Context, addr, keyPath string) Status {
	st := Status{Source: Repo}
	abi, err := androidtv.ABITell(ctx, addr, keyPath)
	if err != nil {
		st.Error = "the box did not answer: " + err.Error()
		return st
	}
	st.ABI = abi
	st.Installed, st.Package, st.Version = installed(ctx, addr, keyPath)
	rel, err := latest(ctx)
	if err != nil {
		st.Error = "could not read the SmartTube release: " + err.Error()
		return st
	}
	st.Latest, st.LatestName = rel.Tag, rel.Version()
	if st.Installed && st.Version != "" {
		st.Update = !sameVersion(st.Version, rel.Tag)
	}
	if a, ok := rel.forABI(abi); ok {
		st.Asset, st.Size = a.Name, a.Size
	} else {
		st.Error = "no SmartTube build for " + abi
	}
	return st
}

func installed(ctx context.Context, addr, keyPath string) (bool, string, string) {
	pkgs, err := androidtv.InstalledPackages(ctx, addr, keyPath, "smarttube")
	if err != nil {
		return false, "", ""
	}
	for _, want := range Packages {
		for _, p := range pkgs {
			if p == want {
				v, _ := androidtv.VersionOf(ctx, addr, keyPath, p)
				return true, p, v
			}
		}
	}
	return false, "", ""
}

// Install downloads the right APK, pushes it and installs it. The box must
// have ADB authorized (Couchlog already uses the same key).
func Install(ctx context.Context, addr, keyPath string) (Status, error) {
	st := Check(ctx, addr, keyPath)
	if st.Error != "" {
		return st, errors.New(st.Error)
	}
	rel, err := latest(ctx)
	if err != nil {
		return st, err
	}
	asset, ok := rel.forABI(st.ABI)
	if !ok {
		return st, fmt.Errorf("no SmartTube build for %s", st.ABI)
	}
	if asset.Size > 200<<20 {
		return st, fmt.Errorf("the APK is unexpectedly large (%d bytes)", asset.Size)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return st, err
	}
	req.Header.Set("User-Agent", "couchlog")
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return st, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("download: %s", resp.Status)
	}

	remote := "/data/local/tmp/smarttube.apk"
	if err := androidtv.Push(ctx, addr, keyPath, io.LimitReader(resp.Body, 200<<20), remote); err != nil {
		return st, fmt.Errorf("push: %w", err)
	}
	out, err := androidtv.Run(ctx, addr, keyPath, "pm install -r "+remote, 2*time.Minute)
	if err != nil {
		return st, fmt.Errorf("install: %w", err)
	}
	androidtv.Run(ctx, addr, keyPath, "rm -f "+remote, 15*time.Second)
	if !strings.Contains(out, "Success") {
		return st, fmt.Errorf("install: %s", strings.TrimSpace(out))
	}
	return Check(ctx, addr, keyPath), nil
}

// Uninstall removes SmartTube, in case a wrong build got installed.
func Uninstall(ctx context.Context, addr, keyPath, pkg string) error {
	if pkg == "" {
		return errors.New("no package")
	}
	out, err := androidtv.Run(ctx, addr, keyPath, "pm uninstall "+pkg, time.Minute)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "Success") {
		return fmt.Errorf("uninstall: %s", strings.TrimSpace(out))
	}
	return nil
}

type asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

type release struct {
	Tag    string  `json:"tag_name"`
	Name   string  `json:"name"`
	Assets []asset `json:"assets"`
}

// sameVersion compares "32.80" and "32.80s": the numbers, not the letter.
func sameVersion(have, tag string) bool {
	return leadingNums(have) != "" && leadingNums(have) == leadingNums(tag)
}

func leadingNums(s string) string {
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	return strings.TrimSuffix(s[:i], ".")
}

// Version is the release as a person reads it ("32.80 Stable").
func (r *release) Version() string {
	if r.Name != "" {
		return r.Name
	}
	return r.Tag
}

func (r *release) forABI(abi string) (asset, bool) {
	want := abi
	switch {
	case strings.HasPrefix(abi, "arm64"):
		want = "arm64-v8a"
	case strings.HasPrefix(abi, "armeabi"):
		want = "armeabi-v7a"
	case strings.HasPrefix(abi, "x86_64"):
		want = "x86"
	case strings.HasPrefix(abi, "x86"):
		want = "x86"
	}
	for _, a := range r.Assets {
		if strings.HasSuffix(a.Name, ".apk") && strings.Contains(a.Name, want) {
			return a, true
		}
	}
	for _, a := range r.Assets {
		if strings.HasSuffix(a.Name, ".apk") && strings.Contains(a.Name, "universal") {
			return a, true
		}
	}
	return asset{}, false
}

var (
	relMu sync.Mutex
	relAt time.Time
	rel   *release
)

// latest is cached for half an hour, so opening the screen does not spend
// GitHub's unauthenticated rate limit.
func latest(ctx context.Context) (*release, error) {
	relMu.Lock()
	defer relMu.Unlock()
	if rel != nil && time.Since(relAt) < 30*time.Minute {
		return rel, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "couchlog")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if r.Tag == "" || len(r.Assets) == 0 {
		return nil, errors.New("the release is empty")
	}
	rel, relAt = &r, time.Now()
	return rel, nil
}

// ResetCache forgets the cached release (tests).
func ResetCache() {
	relMu.Lock()
	rel = nil
	relMu.Unlock()
}
