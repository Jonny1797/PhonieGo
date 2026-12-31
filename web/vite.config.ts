import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// The build goes into the Go program (internal/web/dist), which embeds it.
export default defineConfig({
  plugins: [svelte()],
  base: './',
  build: { outDir: '../internal/web/dist', emptyOutDir: true, assetsInlineLimit: 0 },
  // npm run dev talks to a box started with: go run ./cmd/phoniego -data ./data -music ./music -listen 127.0.0.1:8080
  // The long form: with the short one Vite changes the host, and the box refuses the change as "request from another website".
  server: {
    host: true,
    proxy: {
      '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false },
      '/dev': { target: 'http://127.0.0.1:8080', changeOrigin: false },
    },
  },
})
