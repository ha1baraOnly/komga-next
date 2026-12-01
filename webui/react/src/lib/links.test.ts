import { describe, expect, it } from 'vitest'

import { isSafeWebLink } from './links'

describe('isSafeWebLink', () => {
  it('accepts absolute http and https urls', () => {
    expect(isSafeWebLink('https://example.com/a?b=1')).toBe(true)
    expect(isSafeWebLink(' http://example.com ')).toBe(true)
  })

  it('rejects other protocols and relative urls', () => {
    expect(isSafeWebLink('javascript:alert(1)')).toBe(false)
    expect(isSafeWebLink('data:text/html,hi')).toBe(false)
    expect(isSafeWebLink('/relative/path')).toBe(false)
    expect(isSafeWebLink('')).toBe(false)
  })
})
