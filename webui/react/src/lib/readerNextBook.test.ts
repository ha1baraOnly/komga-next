import { describe, expect, test, vi } from 'vitest'

import {
  READER_NEXT_BOOK_EMPTY_RETRY_COOLDOWN_MS,
  ReaderNextBookRequestGuard,
  buildReaderNextBookRequestKey,
  buildReaderNextBookSearch,
  isRandomNextBookMode,
  isSearchNextBookMode,
  resolveReaderPinnedLibraryIds,
} from './readerNextBook'

describe('reader next-book helpers', () => {
  test('random modes send a search payload', () => {
    expect(isSearchNextBookMode('random')).toBe(true)
    expect(isSearchNextBookMode('all-random')).toBe(true)
    expect(isSearchNextBookMode('series')).toBe(false)
  })

  test('single-library search keeps the library scope and random sort', () => {
    const search = buildReaderNextBookSearch(['lib-current'], 'name,desc', true)
    expect(search.sort).toEqual(['random,asc'])
    expect(JSON.stringify(search.condition)).toContain('lib-current')
  })

  test('request key includes the effective search input', () => {
    const first = buildReaderNextBookRequestKey('book-1', 'random', { sort: ['random,asc'] })
    const second = buildReaderNextBookRequestKey('book-1', 'random', { sort: ['name,asc'] })
    expect(first).not.toEqual(second)
  })

  test.each(['series', 'random', 'library', 'all', 'all-random'] as const)('classifies the %s mode', mode => {
    expect(isSearchNextBookMode(mode)).toBe(mode !== 'series')
    expect(isRandomNextBookMode(mode)).toBe(mode === 'random' || mode === 'all-random')
  })

  test('all-library search includes every resolved library and the requested sort', () => {
    const search = buildReaderNextBookSearch(['lib-a', 'lib-b'], 'metadata.title,desc', false)
    expect(search.sort).toEqual(['metadata.title,desc'])
    expect(JSON.stringify(search.condition)).toContain('lib-a')
    expect(JSON.stringify(search.condition)).toContain('lib-b')
  })

  test('an empty library list still produces an empty anyOf scope', () => {
    const search = buildReaderNextBookSearch([], 'metadata.title,asc', false)
    expect(search.condition).toEqual({ anyOf: [] })
    expect(search.sort).toEqual(['metadata.title,asc'])
  })

  test('all-library scope excludes only explicitly unpinned libraries', () => {
    const settings = JSON.stringify({
      'lib-a': { unpinned: true, order: 2 },
      'lib-b': { unpinned: false, order: 1 },
    })
    expect(resolveReaderPinnedLibraryIds(['lib-a', 'lib-b', 'lib-c'], settings)).toEqual(['lib-b', 'lib-c'])
  })

  test('missing or malformed library settings keep the default pinned scope', () => {
    expect(resolveReaderPinnedLibraryIds(['lib-a'], undefined)).toEqual(['lib-a'])
    expect(resolveReaderPinnedLibraryIds(['lib-a'], '{bad json')).toEqual(['lib-a'])
  })

  test('request guard deduplicates in-flight requests and cools down empty results', async () => {
    const guard = new ReaderNextBookRequestGuard<string | undefined>()
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000)
    let calls = 0
    let resolveFirst: (value: string | undefined) => void = () => undefined

    const first = guard.run('book-1:random:{}', () => {
      calls++
      return new Promise<string | undefined>(resolve => {
        resolveFirst = resolve
      })
    })
    const second = guard.run('book-1:random:{}', () => {
      calls++
      return Promise.resolve('duplicate')
    })

    expect(calls).toBe(1)
    resolveFirst(undefined)
    await expect(first).resolves.toBeUndefined()
    await expect(second).resolves.toBeUndefined()

    const cooledDown = await guard.run('book-1:random:{}', () => {
      calls++
      return Promise.resolve('too-soon')
    })
    expect(cooledDown).toBeUndefined()
    expect(calls).toBe(1)

    now.mockReturnValue(1000 + READER_NEXT_BOOK_EMPTY_RETRY_COOLDOWN_MS + 1)
    await expect(guard.run('book-1:random:{}', () => {
      calls++
      return Promise.resolve('after-cooldown')
    })).resolves.toBe('after-cooldown')
    expect(calls).toBe(2)

    now.mockRestore()
  })

  test('a stale completion cannot replace the current in-flight request', async () => {
    const guard = new ReaderNextBookRequestGuard<string>()
    const oldKey = buildReaderNextBookRequestKey('book-1', 'random', { sort: ['random,asc'] })
    const currentKey = buildReaderNextBookRequestKey('book-1', 'library', { sort: ['name,asc'] })
    let resolveOld: (value: string) => void = () => undefined
    let resolveCurrent: (value: string) => void = () => undefined
    const duplicate = vi.fn().mockResolvedValue('duplicate')

    const oldRequest = guard.run(oldKey, () => new Promise<string>(resolve => {
      resolveOld = resolve
    }))
    const currentRequest = guard.run(currentKey, () => new Promise<string>(resolve => {
      resolveCurrent = resolve
    }))

    resolveOld('old-book')
    await expect(oldRequest).resolves.toBe('old-book')
    expect(guard.isCurrent(oldKey)).toBe(false)
    expect(guard.isCurrent(currentKey)).toBe(true)
    const repeatedCurrentRequest = guard.run(currentKey, duplicate)
    expect(duplicate).not.toHaveBeenCalled()

    resolveCurrent('current-book')
    await expect(currentRequest).resolves.toBe('current-book')
    await expect(repeatedCurrentRequest).resolves.toBe('current-book')
  })

  test('a stale empty result cannot cool down the current search', async () => {
    const guard = new ReaderNextBookRequestGuard<string | undefined>()
    let resolveOld: (value: string | undefined) => void = () => undefined
    const oldRequest = guard.run('old-search', () => new Promise<string | undefined>(resolve => {
      resolveOld = resolve
    }))

    await expect(guard.run('current-search', () => Promise.resolve('current-book'))).resolves.toBe('current-book')
    resolveOld(undefined)
    await oldRequest

    await expect(guard.run('current-search', () => Promise.resolve('next-book'))).resolves.toBe('next-book')
    expect(guard.isCurrent('current-search')).toBe(true)
  })
})
