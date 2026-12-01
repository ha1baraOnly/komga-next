import { fileURLToPath } from 'node:url'

import { defineConfig } from '@playwright/test'

import { loopbackBackend, smokeDefaults } from './e2e/config'

const { host, port, url: baseURL } = loopbackBackend(25613)
const staticPath = process.env.KOMGA_E2E_STATIC_PATH ?? fileURLToPath(new URL('../dist', import.meta.url))

export default defineConfig({
  ...smokeDefaults,
  testMatch: ['**/smoke.spec.ts', '**/delivery.spec.ts'],
  use: { ...smokeDefaults.use, baseURL },
  webServer: {
    command: 'bash e2e/start-backend.sh',
    url: `${baseURL}/health`,
    timeout: 180_000,
    reuseExistingServer: false,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 30_000 },
    env: {
      SERVER_HOST: host,
      SERVER_PORT: String(port),
      KOMGA_E2E_STATIC_PATH: staticPath,
      ...(process.env.KOMGA_E2E_BINARY ? { KOMGA_E2E_BINARY: process.env.KOMGA_E2E_BINARY } : {}),
    },
  },
})
