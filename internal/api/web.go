package api

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// webCSP allows local scripts and the Cloudflare analytics beacon. Posts are rendered from
// untrusted Markdown in the browser; this is the second line of defence
// behind the sanitizer there. Images may come from blob: addresses, which
// only the page's own scripts make: an original fetched with its progress
// shown. Frames are the players of the two video sites posts embed from,
// which the page itself puts in, only when a reader asks to play.
const webCSP = "default-src 'self'; script-src 'self' https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https: http:; media-src 'self' blob: https:; frame-src https://player.bilibili.com https://www.youtube-nocookie.com; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

type webFile struct {
	contentType string
	body        []byte
	gzipped     []byte // nil when compression does not pay off
}

// NewWebHandler serves the single-page web UI: its files as they are, and
// index.html for every other path, which the router in the browser resolves.
// The files are few and small, so they are compressed once and kept in memory.
func NewWebHandler(assets fs.FS) (http.Handler, error) {
	files := map[string]*webFile{}
	err := fs.WalkDir(assets, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path.Base(name), ".") {
			return err
		}
		body, err := fs.ReadFile(assets, name)
		if err != nil {
			return err
		}
		f := &webFile{contentType: mime.TypeByExtension(path.Ext(name)), body: body}
		if f.contentType == "" {
			f.contentType = http.DetectContentType(body)
		}
		if isText(f.contentType) {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			zw.Write(body)
			zw.Close()
			if buf.Len() < len(body) {
				f.gzipped = buf.Bytes()
			}
		}
		files["/"+name] = f
		return nil
	})
	if err != nil {
		return nil, err
	}
	index := files["/index.html"]
	if index == nil {
		return nil, errors.New("index.html is missing")
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Unknown API paths get the API's error shape, not a web page.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, newError(http.StatusNotFound, "", "no such endpoint; see /openapi.json"))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, newError(http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed"))
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		f := files[r.URL.Path]
		switch {
		case f == nil && path.Ext(r.URL.Path) != "":
			// A missing file must not come back as an HTML page.
			http.NotFound(w, r)
			return
		case f == nil || f == index:
			f = index
			h.Set("Cache-Control", "no-cache")
			h.Set("Content-Security-Policy", webCSP)
			h.Set("Referrer-Policy", "same-origin")
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			// Build output under /assets/ has a content hash in its name.
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		default:
			h.Set("Cache-Control", "public, max-age=3600")
		}

		body := f.body
		h.Set("Content-Type", f.contentType)
		if f.gzipped != nil {
			h.Add("Vary", "Accept-Encoding")
			if acceptsGzip(r) {
				h.Set("Content-Encoding", "gzip")
				body = f.gzipped
			}
		}
		h.Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method == http.MethodGet {
			w.Write(body)
		}
	}), nil
}

func isText(contentType string) bool {
	for _, prefix := range []string{"text/", "application/javascript", "application/json", "image/svg+xml"} {
		if strings.HasPrefix(contentType, prefix) {
			return true
		}
	}
	return false
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(coding, "gzip") && strings.TrimSpace(params) != "q=0" {
			return true
		}
	}
	return false
}

func writeError(w http.ResponseWriter, e *APIError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.Status)
	json.NewEncoder(w).Encode(e)
}
