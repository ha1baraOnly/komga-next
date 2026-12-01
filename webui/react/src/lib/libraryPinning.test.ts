import { describe, expect, test } from 'vitest'

import {
  mergePinSettings,
  parseLibraryPinSettings,
  pinnedLibraryIds,
  settingsAfterPatch,
  settingsAfterReorder,
  splitPinned,
} from './libraryPinning'

const libraries = [{ id: 'a' }, { id: 'b' }, { id: 'c' }]

describe('parseLibraryPinSettings', () => {
  test('parses a well-formed settings document', () => {
    expect(parseLibraryPinSettings('{"a":{"unpinned":true,"order":2}}')).toEqual({ a: { unpinned: true, order: 2 } })
  })

  test('malformed or missing values fall back to empty settings', () => {
    expect(parseLibraryPinSettings(undefined)).toEqual({})
    expect(parseLibraryPinSettings('')).toEqual({})
    expect(parseLibraryPinSettings('not json')).toEqual({})
    expect(parseLibraryPinSettings('[1,2]')).toEqual({})
  })
})

describe('mergePinSettings', () => {
  test('sorts ordered entries by order value', () => {
    const merged = mergePinSettings(libraries, { a: { order: 2 }, b: { order: 0 }, c: { order: 1 } })
    expect(merged.map((entry) => entry.library.id)).toEqual(['b', 'c', 'a'])
  })

  test('unordered entries keep original order after ordered ones', () => {
    const merged = mergePinSettings(libraries, { b: { order: 0 } })
    expect(merged.map((entry) => entry.library.id)).toEqual(['b', 'a', 'c'])
  })

  test('no settings at all preserves the original sequence', () => {
    const merged = mergePinSettings(libraries, {})
    expect(merged.map((entry) => entry.library.id)).toEqual(['a', 'b', 'c'])
    expect(merged.every((entry) => !entry.unpinned)).toBe(true)
  })

  test('marks explicit unpinned entries only', () => {
    const merged = mergePinSettings(libraries, { c: { unpinned: true } })
    expect(merged.find((entry) => entry.library.id === 'c')?.unpinned).toBe(true)
    expect(merged.find((entry) => entry.library.id === 'a')?.unpinned).toBe(false)
  })
})

describe('splitPinned', () => {
  test('splits pinned and unpinned while keeping the order', () => {
    const { pinned, unpinned } = splitPinned(libraries, {
      a: { order: 0 },
      b: { order: 1, unpinned: true },
      c: { order: 2 },
    })
    expect(pinned.map((library) => library.id)).toEqual(['a', 'c'])
    expect(unpinned.map((library) => library.id)).toEqual(['b'])
  })
})

describe('settingsAfterReorder', () => {
  test('assigns positional order to every library and keeps unpinned flags', () => {
    const next = settingsAfterReorder({ a: { unpinned: true } }, ['c', 'a', 'b'])
    expect(next).toEqual({
      c: { order: 0 },
      a: { unpinned: true, order: 1 },
      b: { order: 2 },
    })
  })
})

describe('settingsAfterPatch', () => {
  test('merges the patch into the existing entry', () => {
    const next = settingsAfterPatch({ a: { order: 3 } }, 'a', { unpinned: true })
    expect(next.a).toEqual({ order: 3, unpinned: true })
  })

  test('creates the entry when missing', () => {
    const next = settingsAfterPatch({}, 'a', { unpinned: false })
    expect(next.a).toEqual({ unpinned: false })
  })
})

describe('pinnedLibraryIds', () => {
  test('drops only explicit unpinned entries', () => {
    expect(pinnedLibraryIds(['a', 'b', 'c'], { b: { unpinned: true } })).toEqual(['a', 'c'])
    expect(pinnedLibraryIds(['a', 'b'], {})).toEqual(['a', 'b'])
    expect(pinnedLibraryIds(['a'], { a: { unpinned: true } })).toEqual([])
  })
})
