import { describe, expect, test } from 'vitest'

import { AUTO_READ_DEFAULTS, isValidAutoReadInterval, normalizeAutoReadSettings } from './readerAutoRead'

describe('reader-auto-read settings normalization', () => {
  test('missing persisted object yields compatibility defaults', () => {
    expect(normalizeAutoReadSettings(undefined)).toEqual(AUTO_READ_DEFAULTS)
    expect(normalizeAutoReadSettings({})).toEqual(AUTO_READ_DEFAULTS)
  })

  test('partially missing keys fall back to defaults individually', () => {
    expect(normalizeAutoReadSettings({ interval: 10 })).toEqual({ interval: 10, autoNext: AUTO_READ_DEFAULTS.autoNext })
    expect(normalizeAutoReadSettings({ autoNext: false })).toEqual({ interval: AUTO_READ_DEFAULTS.interval, autoNext: false })
  })

  test('out-of-range or wrong-typed values fall back to defaults', () => {
    expect(normalizeAutoReadSettings({ interval: 0 }).interval).toBe(AUTO_READ_DEFAULTS.interval)
    expect(normalizeAutoReadSettings({ interval: 31 }).interval).toBe(AUTO_READ_DEFAULTS.interval)
    expect(normalizeAutoReadSettings({ interval: Number.NaN }).interval).toBe(AUTO_READ_DEFAULTS.interval)
    expect(normalizeAutoReadSettings({ autoNext: 'yes' as unknown as boolean }).autoNext).toBe(AUTO_READ_DEFAULTS.autoNext)
  })

  test('boundary values are accepted', () => {
    expect(isValidAutoReadInterval(1)).toBe(true)
    expect(isValidAutoReadInterval(30)).toBe(true)
    expect(normalizeAutoReadSettings({ interval: 1, autoNext: false })).toEqual({ interval: 1, autoNext: false })
  })
})
