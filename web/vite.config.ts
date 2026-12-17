/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      // 'prompt' instead of 'autoUpdate': an automatic reload when a new
      // version activates could throw away what someone is typing or uploading.
      registerType: 'prompt',
      includeAssets: ['favicon.ico', 'icons/apple-touch-icon.png'],
      manifest: {
        name: 'GoTree',
        short_name: 'GoTree',
        description: 'Self-hosted family tree',
        theme_color: '#123326',
        background_color: '#f5f6f3',
        display: 'standalone',
        start_url: '/',
        icons: [
          { src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' },
          { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png' },
          { src: '/icons/maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        // Only the app shell is cached; API data must always come from the
        // server, since offline editing is not supported. Calendar feeds are
        // served by the server too, and a browser opening one must get the
        // .ics file, not the app.
        navigateFallbackDenylist: [/^\/api\//, /^\/ical\//],
        // The bundled fonts for Latin scripts, so the app keeps its type
        // offline; the other subsets load only where a page needs them.
        globPatterns: ['**/*.{js,css,html}', 'assets/*-latin-*.woff2'],
        runtimeCaching: [],
      },
    }),
  ],
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    include: ['src/**/*.test.{ts,tsx}'],
  },
})
