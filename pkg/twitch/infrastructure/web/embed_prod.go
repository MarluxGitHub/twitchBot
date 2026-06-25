//go:build embed

package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// distFS holds the built Vite frontend. Vite is configured (web/vite.config.ts)
// to emit its build here, into the package directory, so go:embed can pick it
// up. Build with: `npm --prefix web run build && go build -tags embed ./cmd/bot`.
//
//go:embed all:dist
var distFS embed.FS

// registerStatic (prod build) serves the embedded SPA, falling back to
// index.html so client-side overlay routes (e.g. /overlay/deaths) resolve.
func registerStatic(mux *http.ServeMux) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if path := strings.TrimPrefix(r.URL.Path, "/"); path != "" {
			if _, err := fs.Stat(sub, path); err == nil {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback for client-side routes.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
}
