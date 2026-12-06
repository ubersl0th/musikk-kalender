// Package assets serves static files (CSS, JS, fonts). In production they are
// embedded in the binary; in dev mode they are read from disk so Tailwind
// rebuilds show up without recompiling.
package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
)

//go:embed css js fonts
var embedded embed.FS

type Assets struct {
	fsys fs.FS
	dev  bool

	mu     sync.Mutex
	hashes map[string]string
}

// New returns an asset server. dir is only used when dev is true.
func New(dev bool, dir string) *Assets {
	var fsys fs.FS = embedded
	if dev {
		fsys = os.DirFS(dir)
	}
	return &Assets{fsys: fsys, dev: dev, hashes: map[string]string{}}
}

// URL returns a cache-busting URL like /assets/css/output.css?v=1a2b3c4d.
func (a *Assets) URL(name string) string {
	if a.dev {
		return "/assets/" + name
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h, ok := a.hashes[name]
	if !ok {
		b, err := fs.ReadFile(a.fsys, name)
		if err == nil {
			sum := sha256.Sum256(b)
			h = hex.EncodeToString(sum[:4])
		}
		a.hashes[name] = h
	}
	if h == "" {
		return "/assets/" + name
	}
	return "/assets/" + name + "?v=" + h
}

// Handler serves files under /assets/.
func (a *Assets) Handler() http.Handler {
	files := http.StripPrefix("/assets/", http.FileServerFS(a.fsys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") || strings.HasSuffix(r.URL.Path, ".go") {
			http.NotFound(w, r)
			return
		}
		switch {
		case a.dev:
			w.Header().Set("Cache-Control", "no-cache")
		case r.URL.Query().Get("v") != "" || strings.HasPrefix(r.URL.Path, "/assets/fonts/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		files.ServeHTTP(w, r)
	})
}
