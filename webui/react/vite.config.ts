import { fileURLToPath, URL } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

import { precompress } from './scripts/precompress.mjs'
import { resources } from './src/lib/locales/resources.ts'

const localeResourcesPath = fileURLToPath(new URL('./src/lib/locales/resources.ts', import.meta.url))
let precomputeLocales = true

const backend = process.env.KOMGA_DEV_BACKEND ?? 'http://localhost:25600'
const backendUrl = new URL(backend)
const backendHostname = backendUrl.hostname.replace(/^\[(.*)\]$/, '$1')
const loopbackBackend =
  backendHostname === 'localhost' ||
  backendHostname === 'localhost.' ||
  backendHostname.startsWith('127.') ||
  backendHostname === '::1' ||
  backendHostname === '0.0.0.0' ||
  backendHostname === '::'
const proxyOptions = {
  target: backend,
  // Keep the browser host for the local backend so OIDC callbacks still return to the dev server.
  // Remote ingresses route by their public hostname, so rewrite the host when targeting them.
  changeOrigin: !loopbackBackend,
  // POSTs carry Origin even on the same-origin dev server. Remote backends enforce CORS/CSRF
  // against their public origin, so align it with the rewritten Host header.
  ...(loopbackBackend ? {} : { headers: { origin: backendUrl.origin } }),
}

export default defineConfig(({ command }) => ({
  base: command === 'build' ? './' : '/',
  cacheDir: command === 'serve' ? process.env.KOMGA_DEV_CACHE_DIR : undefined,
  build: {
    // The Go binary embeds `webui/dist`; the React build owns that directory.
    outDir: '../dist',
    emptyOutDir: true,
    rolldownOptions: {
      output: {
        codeSplitting: {
          // Capture only dependencies already needed at startup. Lazy forms and
          // the EPUB engine stay under automatic route/dialog splitting.
          groups: [{ name: 'vendor-initial', test: /node_modules/, tags: ['$initial'] }],
        },
      },
    },
  },
  plugins: [
    tailwindcss(),
    react(),
    {
      name: 'komga-precomputed-locales',
      apply: 'build',
      configResolved(config) {
        // Build watch does not reload config dependencies; retain live imports.
        precomputeLocales = !config.build.watch
      },
      transform(_code, id) {
        if (precomputeLocales && id === localeResourcesPath) {
          return { code: `export const resources = ${JSON.stringify(resources)}`, map: null }
        }
      },
    },
    {
      name: 'komga-static-precompression',
      apply: 'build',
      async writeBundle(options) {
        // This hook runs only for written builds and respects --outDir.
        if (options.dir) {
          const totals = await precompress(options.dir)
          console.info('Static precompression:', JSON.stringify(totals))
        }
      },
    },
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 8081,
    proxy: {
      '/api': proxyOptions,
      '/sse': proxyOptions,
      '/opds': proxyOptions,
      '/oauth2': proxyOptions,
      '/login/oauth2': proxyOptions,
    },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts'],
  },
}))
