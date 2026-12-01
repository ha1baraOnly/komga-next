import { resolve } from 'node:path'

import { defineConfig } from '@playwright/test'

import production from './playwright.production.config'

const output = resolve(process.env.KOMGA_PERF_OUTPUT ?? '../../temp/frontend-perf/candidate')
process.env.KOMGA_PERF_OUTPUT = output
process.env.KOMGA_PERF_FIXTURES = resolve(process.env.KOMGA_PERF_FIXTURES ?? '../../temp/frontend-perf/fixtures')
process.env.KOMGA_E2E_RUNTIME_INFO = resolve(output, 'runtime.json')
const server = production.webServer
if (!server || Array.isArray(server)) throw new Error('Profiling requires one isolated Go server')

export default defineConfig({
  ...production,
  testMatch: '**/performance.spec.ts',
  globalSetup: './e2e/perf-seed.ts',
  outputDir: resolve(output, 'playwright'),
  timeout: 600_000,
  expect: { timeout: 30_000 },
  use: {
    ...production.use,
    viewport: { width: 1365, height: 900 },
    reducedMotion: 'no-preference',
    trace: 'off',
    video: 'off',
    screenshot: 'only-on-failure',
  },
  webServer: {
    ...server,
    env: {
      ...server.env,
      KOMGA_E2E_FONT_FIXTURE: '1',
      KOMGA_E2E_RUNTIME_INFO: process.env.KOMGA_E2E_RUNTIME_INFO,
    },
  },
})
