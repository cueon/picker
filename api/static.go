package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

type asset struct {
	data  []byte
	etag  string
	ctype string
}

// staticHandler serves the built web UI. Everything is read into memory once,
// because it is embedded in the binary and never changes while it runs.
//
// Files under /_next/static/ carry a hash of their content in the name, so they
// are kept for a year. Everything else (the pages, the icon, the preview image)
// may change with a deploy under the same name, so the browser keeps a copy but
// asks every time whether it is still current; the ETag makes that a 304.
func staticHandler(fsys fs.FS) http.Handler {
	assets := map[string]asset{}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil
		}
		sum := sha256.Sum256(data)
		ctype := mime.TypeByExtension(path.Ext(p))
		if ctype == "" {
			ctype = http.DetectContentType(data)
		}
		assets["/"+p] = asset{data: data, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: ctype}
		return nil
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := path.Clean("/" + r.URL.Path)
		a, ok := assets[p]
		if !ok {
			if index, isDir := assets[path.Join(p, "index.html")]; isDir {
				if !strings.HasSuffix(r.URL.Path, "/") {
					http.Redirect(w, r, p+"/"+queryOf(r), http.StatusMovedPermanently)
					return
				}
				a, ok = index, true
			}
		}
		if !ok {
			http.NotFound(w, r)
			return
		}

		h := w.Header()
		h.Set("ETag", a.etag)
		h.Set("Content-Type", a.ctype)
		if strings.HasPrefix(p, "/_next/static/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		// ServeContent answers If-None-Match with a 304 and handles ranges and HEAD.
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.data))
	})
}

func queryOf(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return ""
	}
	return "?" + r.URL.RawQuery
}
