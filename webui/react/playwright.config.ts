import { defineConfig } from '@playwright/test'

import { loopbackBackend, readPort, smokeDefaults } from './e2e/config'

const { host, port, url } = loopbackBackend(25600)
const webPort = readPort('KOMGA_E2E_WEB_PORT', 4173)
if (host === '127.0.0.1' && port === webPort) {
  throw new Error('The Go backend and Vite need separate ports on the same address')
}
const baseURL = `http://127.0.0.1:${webPort}`

export default defineConfig({
  ...smokeDefaults,
  testMatch: '**/smoke.spec.ts',
  use: { ...smokeDefaults.use, baseURL },
  webServer: [
    {
      command: 'bash e2e/start-backend.sh',
      url: `${url}/health`,
      timeout: 180_000,
      reuseExistingServer: false,
      gracefulShutdown: { signal: 'SIGTERM', timeout: 30_000 },
      env: { SERVER_HOST: host, SERVER_PORT: String(port) },
    },
    {
      command: `npm run dev -- --host 127.0.0.1 --port ${webPort} --strictPort`,
      url: baseURL,
      timeout: 60_000,
      reuseExistingServer: false,
      env: {
        KOMGA_DEV_BACKEND: url,
        KOMGA_DEV_CACHE_DIR: `node_modules/.vite-e2e-${webPort}`,
      },
    },
  ],
})
