import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The production build is emitted into the Go web package so `go:embed` (built
// with `-tags embed`) can serve it as a single binary. In dev, Vite serves the
// UI on :5173 and proxies /api and /ws to the Go overlay server on :8080.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../pkg/twitch/infrastructure/web/dist',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:8080',
      '/ws': { target: 'ws://127.0.0.1:8080', ws: true },
    },
  },
})
