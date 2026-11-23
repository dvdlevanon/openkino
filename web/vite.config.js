import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// `npm run dev` proxies the API and media to an `openkino serve` on
// OPENKINO_URL (default http://localhost:8080).
const server = process.env.OPENKINO_URL || 'http://localhost:8080';

export default defineConfig(({ command }) => ({
  plugins: [
    svelte({
      // A build with a Svelte warning (a11y, reactivity) fails.
      onwarn(warning, handler) {
        if (command === 'build') throw new Error(`${warning.filename}:${warning.start?.line}: ${warning.message}`);
        handler(warning);
      },
    }),
  ],
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: { proxy: { '/api': server, '/media': server, '/img': server } },
}));
