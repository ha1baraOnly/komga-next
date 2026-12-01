import { describe, expect, it } from 'vitest'

import {
  bookFormatBadgeVariant,
  formatLanguageName,
  groupAndSortAuthors,
  seriesStatusBadgeVariant,
} from './detailMetadata'

describe('detailMetadata', () => {
  it('maps series statuses to semantic badge variants', () => {
    expect(seriesStatusBadgeVariant('ENDED')).toBe('success')
    expect(seriesStatusBadgeVariant('ONGOING')).toBe('info')
    expect(seriesStatusBadgeVariant('HIATUS')).toBe('warning')
    expect(seriesStatusBadgeVariant('ABANDONED')).toBe('destructive')
  })

  it('maps book media types to readable labels and high-contrast variants', () => {
    expect(bookFormatBadgeVariant({ mediaType: 'application/zip' })).toEqual({ label: 'CBZ', variant: 'success' })
    expect(bookFormatBadgeVariant({ mediaType: 'application/x-rar-compressed' })).toEqual({
      label: 'CBR',
      variant: 'info',
    })
    expect(bookFormatBadgeVariant({ mediaType: 'application/pdf' })).toEqual({ label: 'PDF', variant: 'warning' })
    expect(bookFormatBadgeVariant({ mediaType: 'application/epub+zip', epubIsKepub: true })).toEqual({
      label: 'KEPUB',
      variant: 'default',
    })
  })

  it('groups, deduplicates, and sorts authors in canonical role order', () => {
    const grouped = groupAndSortAuthors([
      { name: 'Zed', role: 'custom' },
      { name: 'Bob', role: 'penciller' },
      { name: 'Alice', role: 'writer' },
      { name: 'Alice', role: 'writer' },
      { name: 'Charlie', role: 'writer' },
      { name: 'Dana', role: 'colorist' },
    ])

    expect(grouped).toEqual([
      ['writer', ['Alice', 'Charlie']],
      ['penciller', ['Bob']],
      ['colorist', ['Dana']],
      ['custom', ['Zed']],
    ])
  })

  it('formats ISO language tags cleanly and falls back safely', () => {
    expect(formatLanguageName('ja', 'en')).toBe('Japanese')
    expect(formatLanguageName('invalid-tag-$$$', 'en')).toBe('invalid-tag-$$$')
  })
})
