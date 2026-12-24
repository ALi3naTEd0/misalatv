// Package update keeps MiSalaTV current: it looks for newer releases on
// GitHub and, where it was installed for one user (the Windows installer, the
// Linux and macOS archives), puts them in place by itself while nothing
// plays. Where the system keeps programs (packages, Docker, a Store) it only
// says there is one.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// ReleasesURL is where MiSalaTV's releases are downloaded from.
const ReleasesURL = "https://github.com/ALi3naTEd0/misalatv/releases/download"

// Released: a version a release carries (0.1.0, 0.1.0-beta.3), not a hand
// build's (0.1.0-beta.3-dev.2.gabc1234) or a dry run's.
func Released(v string) bool {
	return semver.IsValid("v"+v) && !strings.Contains(v, "dev") && !strings.Contains(v, "dryrun")
}

// Base is the release a version comes from: itself, or the one a build made
// from the code was made after (0.1.0-beta.3-dev.2.gabc1234 is beta.3 and 2
// commits). A build that names none stays as it is.
func Base(v string) string { return afterRelease.ReplaceAllString(v, "") }

var afterRelease = regexp.MustCompile(`-dev\.[0-9]+\.g[0-9a-f]+$`)

// Newer says whether version b comes after a.
func Newer(a, b string) bool { return semver.Compare("v"+a, "v"+b) < 0 }

// Fetch downloads the release's file name into dir, checked against the
// release's checksums.txt, once; the path of the kept copy.
func Fetch(ctx context.Context, hc *http.Client, base, version, name, dir string) (string, error) {
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if base == "" {
		base = ReleasesURL
	}
	base += "/v" + version + "/"
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	get := func(name string, limit int64, w io.Writer) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name, nil)
		if err != nil {
			return err
		}
		resp, err := hc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s", name, resp.Status)
		}
		n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
		if err == nil && n > limit {
			err = fmt.Errorf("%s: larger than %d bytes", name, limit)
		}
		return err
	}
	var sums strings.Builder
	if err := get("checksums.txt", 64<<10, &sums); err != nil {
		return "", err
	}
	want := ""
	for _, line := range strings.Split(sums.String(), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return "", fmt.Errorf("the release lists no %s", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	err = errors.Join(get(name, 200<<20, io.MultiWriter(tmp, h)), tmp.Close())
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("%s does not match the release's checksum", name)
	}
	return path, os.Rename(tmp.Name(), path)
}
