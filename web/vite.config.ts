import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Dev: `npm run dev` here, with the Go server on :8000 (`go run .` in the repo root).
const backend = process.env.LT_BACKEND || 'http://127.0.0.1:8000';

export default defineConfig({
  plugins: [svelte()],
  build: { outDir: 'dist', emptyOutDir: true, target: 'es2022', cssCodeSplit: false },
  server: {
    port: 5173,
    proxy: { '/api': backend, '/stream': backend, '/healthz': backend }
  }
});
