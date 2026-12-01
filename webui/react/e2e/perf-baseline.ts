import { execFileSync } from 'node:child_process'

import knownBaselines from './perf-baselines.json' with { type: 'json' }

export const variant = process.env.KOMGA_PERF_VARIANT ?? 'candidate'
if (!['baseline', 'candidate'].includes(variant)) throw new Error('Unknown performance variant')
export const revision = process.env.KOMGA_PERF_REVISION ?? execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim()
const records: Record<string, { historyEntityRequests: number; epubCssMimeDefect: boolean; reason: string }> = knownBaselines
export const compatibility = variant === 'baseline' ? records[revision] : undefined
export const expectedHistoryEntities = compatibility?.historyEntityRequests ?? 0
export const allowMissingBaselineFont = process.env.KOMGA_PERF_ALLOW_MISSING_FONT === '1'
if (allowMissingBaselineFont && !compatibility?.epubCssMimeDefect) {
  throw new Error('Missing EPUB font is permitted only for a documented baseline revision with the known CSS MIME defect')
}
