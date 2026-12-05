// Package web embeds the dashboard (built from misalatv/web with `npm run
// build`) in the binary, so MiSalaTV stays one file with nothing to install.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the dashboard. Paths that are not files get index.html, so
// the app's own routes work on reload; hashed assets are cached for good.
func Handler() http.Handler {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" || p == "." {
			p = "index.html"
		}
		if _, err := fs.Stat(root, p); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

var reBundle = regexp.MustCompile(`src="\.?/assets/([^"]+\.js)"`)

// Build names the dashboard this binary serves (its main bundle, whose name
// changes with every build). A page left open compares it with its own and
// reloads itself after an update.
func Build() string {
	b, err := dist.ReadFile("dist/index.html")
	if err != nil {
		return ""
	}
	if m := reBundle.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}
