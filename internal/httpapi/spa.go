package httpapi

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// NewSPAHandler serves static assets from assets and falls back to index.html
// for client-side routes. Requests under /api/ never fall back to index.html.
func NewSPAHandler(assets fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "route not found",
			})
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "route not found",
			})
			return
		}

		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}

		if info, err := fs.Stat(assets, clean); err == nil && !info.IsDir() {
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if isNoCacheSPAFile(clean) {
				w.Header().Set("Cache-Control", "no-cache")
			} else {
				// Icons have no content hash in their name, so let browsers reuse them for a day only.
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			if path.Ext(clean) == ".webmanifest" {
				// Not in Go's built-in table, and minimal hosts have no system one.
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		// Missing static file with an explicit extension -> 404 (not index.html).
		if strings.Contains(path.Base(clean), ".") && clean != "index.html" {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "asset not found",
			})
			return
		}

		indexBytes, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			WriteProblem(w, Problem{
				Type:   "https://coffeelog.local/problems/not-found",
				Title:  "Not Found",
				Status: http.StatusNotFound,
				Detail: "SPA index not found",
			})
			return
		}
		w.Header().Set("Content-Type", mime.TypeByExtension(".html"))
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(indexBytes)
		}
	})
}

func isNoCacheSPAFile(name string) bool {
	switch name {
	case "index.html", "sw.js", "registerSW.js", "manifest.webmanifest":
		return true
	default:
		return false
	}
}
