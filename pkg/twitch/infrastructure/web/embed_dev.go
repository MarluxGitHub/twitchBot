//go:build !embed

package web

import "net/http"

// registerStatic (dev build) does NOT serve the overlay UI. During development
// run the Vite dev server (`cd web && npm run dev`) and open overlays from it
// (e.g. http://localhost:5173/overlay/deaths); Vite proxies /api and /ws back
// here. Hitting the Go server's root directly just prints how to proceed.
//
// The embedded production build is compiled in via embed_prod.go with
// `go build -tags embed` after `npm --prefix web run build`.
func registerStatic(mux *http.ServeMux) {
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(
			"Dev build: the overlay UI is served by Vite.\n" +
				"  cd web && npm run dev   ->   http://localhost:5173/overlay/deaths\n\n" +
				"For an embedded production binary:\n" +
				"  npm --prefix web run build && go build -tags embed ./cmd/bot\n",
		))
	})
}
