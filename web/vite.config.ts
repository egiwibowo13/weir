import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    // The Go binary embeds this folder (internal/web).
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    // Fonts stay separate files, so the content security policy needs no data: URLs.
    assetsInlineLimit: 0,
  },
  server: {
    proxy: {
      // Same origin as in production, so the session cookie works.
      '/admin/': 'http://localhost:8081',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'scripts/**/*.test.mjs'],
  },
})
