import { describe, expect, it, vi } from 'vitest'
import type { Locator } from '@d-i-t-a/reader'

import type { ReaderProgression } from '@/lib/readerProgress'

vi.mock('@/lib/urls', async importOriginal => {
  const original = await importOriginal<typeof import('@/lib/urls')>()
  const apiOriginNoSlash = 'https://reader.test/komga'
  const join = (path: string) => `${apiOriginNoSlash}${path.startsWith('/') ? path : `/${path}`}`
  return {
    ...original,
    urls: {
      ...original.urls,
      apiOriginNoSlash,
      pageOrigin: 'https://reader.test',
    },
    apiUrl: (path: string) => join(path),
    absoluteApiUrl: (path: string) => join(path),
  }
})

import { createR2Progression, r2ProgressionToReadingPosition, toReaderLocatorFromHref, toReaderNavigationTarget } from './readium'

describe('Readium location boundaries', () => {
  it('normalizes a resource URL and decodes its fragment', () => {
    expect(toReaderLocatorFromHref('https://reader.test/komga/api/v1/books/book-1/resource/OEBPS/../Text/chapter.xhtml#part%202')).toEqual({
      href: 'Text/chapter.xhtml',
      fragment: 'part 2',
    })
  })

  it('resolves a relative chapter link against the current chapter', () => {
    expect(toReaderNavigationTarget('../Text/chapter.xhtml#part%202', 'book-1', 'OEBPS/Chapters/start.xhtml')).toEqual({
      href: 'https://reader.test/komga/api/v1/books/book-1/resource/OEBPS/Text/chapter.xhtml',
      fragment: 'part 2',
    })
  })

  it('retains an absolute resource link and a malformed fragment', () => {
    expect(toReaderNavigationTarget('/komga/api/v1/books/book-1/resource/Text/chapter.xhtml#bad%ZZ', 'book-1')).toEqual({
      href: 'https://reader.test/komga/api/v1/books/book-1/resource/Text/chapter.xhtml',
      fragment: 'bad%ZZ',
    })
  })

  it('a missing saved progression starts without a reading position', () => {
    expect(r2ProgressionToReadingPosition(undefined, 'book-1')).toBeUndefined()
  })

  it('restores a saved relative href, fragment, and zero progression', () => {
    const progression: ReaderProgression = {
      modified: '2026-01-01T00:00:00.000Z',
      device: { id: 'device-1', name: 'test' },
      locator: {
        href: 'Text/chapter.xhtml',
        type: 'application/xhtml+xml',
        locations: { fragment: ['part 1'], progression: 0, position: 1, totalProgression: 0 },
      },
    }

    const position = r2ProgressionToReadingPosition(progression, 'book-1')

    expect(position).toMatchObject({
      href: 'https://reader.test/komga/api/v1/books/book-1/resource/Text/chapter.xhtml',
      type: 'application/xhtml+xml',
      locations: { fragment: 'part 1', progression: 0, position: 1, totalProgression: 0 },
    })
    // The engine types expect a Date object; the ISO string from the API/outbox
    // boundary is converted back here and nowhere else.
    expect(position?.created).toBeInstanceOf(Date)
    expect(position?.created.toISOString()).toBe('2026-01-01T00:00:00.000Z')
  })

  it('serializes the engine locator to a publication-relative API locator', () => {
    const locator = {
      href: 'https://reader.test/komga/api/v1/books/book-1/resource/Text/chapter.xhtml#part%201',
      type: 'application/xhtml+xml',
      locations: { fragment: 'part 1', progression: 0, position: 1, totalProgression: 0 },
    } as Locator

    const progression = createR2Progression(locator)

    // The React wire contract keeps ISO strings end to end; no Date objects leak
    // into the outbox or the API layer.
    expect(typeof progression.modified).toBe('string')
    expect(Number.isFinite(Date.parse(progression.modified))).toBe(true)
    expect(progression.locator).toMatchObject({
      href: 'Text/chapter.xhtml',
      type: 'application/xhtml+xml',
      locations: { fragment: ['part 1'], progression: 0, position: 1, totalProgression: 0 },
    })
  })

  it('copies locator text and reuses a credential-free stable device id', () => {
    const locator = { href: 'chapter.xhtml', locations: { position: 1 }, text: { highlight: 'original' } } as Locator
    const first = createR2Progression(locator)
    locator.text!.highlight = 'changed'
    const second = createR2Progression(locator)
    expect(first.locator.text!.highlight).toBe('original')
    expect(first.device.id).toBe(second.device.id)
    expect(first.device.id).not.toBe('unused')
    expect(Object.keys(first.device).sort()).toEqual(['id', 'name'])
  })
})
