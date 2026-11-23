import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// `npm run dev` proxies the API and media to an `openkino serve` on
// OPENKINO_URL (default http://localhost:8080).
const server = process.env.OPENKINO_URL || 'http://localhost:8080';

export default defineConfig({
  plugins: [svelte()],
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: { proxy: { '/api': server, '/media': server, '/img': server } },
});
