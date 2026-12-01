import { isIPv4 } from 'node:net'

import { defineConfig, devices } from '@playwright/test'

export function readPort(name: string, fallback: number): number {
  const port = Number(process.env[name] ?? fallback)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error(`${name} must be a TCP port between 1 and 65535`)
  }
  return port
}

export function loopbackBackend(fallback: number) {
  const host = process.env.KOMGA_E2E_BACKEND_HOST ?? '127.0.0.1'
  if (!isIPv4(host) || !host.startsWith('127.')) {
    throw new Error('KOMGA_E2E_BACKEND_HOST must be an IPv4 loopback address')
  }
  const port = readPort('KOMGA_E2E_BACKEND_PORT', fallback)
  return { host, port, url: `http://${host}:${port}` }
}

export const smokeDefaults = defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/seed.ts',
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 10_000 },
  use: {
    ...devices['Desktop Chrome'],
    locale: 'en-US',
    colorScheme: 'light',
    reducedMotion: 'reduce',
    trace: 'retain-on-failure',
  },
})
