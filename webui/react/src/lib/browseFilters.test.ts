import { describe, expect, it } from 'vitest'

import {
  buildFilterConditions,
  clearFiltersParam,
  cycleFilterValue,
  filtersEmpty,
  parseFiltersParam,
  parseModesParam,
  writeGroupParam,
} from './browseFilters'

describe('cycleFilterValue', () => {
  it('cycles none -> include -> exclude -> none', () => {
    const step1 = cycleFilterValue([], 'Action')
    expect(step1.values).toEqual([{ value: 'Action', exclude: false }])
    expect(step1.addedExclude).toBe(false)

    const step2 = cycleFilterValue(step1.values, 'Action')
    expect(step2.values).toEqual([{ value: 'Action', exclude: true }])
    expect(step2.addedExclude).toBe(true)

    const step3 = cycleFilterValue(step2.values, 'Action')
    expect(step3.values).toEqual([])
    expect(step3.addedExclude).toBe(false)
  })

  it('keeps other values untouched', () => {
    const start = [{ value: 'A', exclude: false }]
    const next = cycleFilterValue(start, 'B')
    expect(next.values).toEqual([
      { value: 'A', exclude: false },
      { value: 'B', exclude: false },
    ])
  })
})

describe('URL params round-trip', () => {
  it('parses includes, excludes and modes', () => {
    const params = new URLSearchParams('genre=Action&genre=Comedy&genre-x=Horror&genre.mode=all&tag=One')
    const filters = parseFiltersParam(params, ['genre', 'tag'])
    expect(filters.genre).toEqual([
      { value: 'Action', exclude: false },
      { value: 'Comedy', exclude: false },
      { value: 'Horror', exclude: true },
    ])
    expect(filters.tag).toEqual([{ value: 'One', exclude: false }])
    expect(parseModesParam(params, ['genre', 'tag'])).toEqual({ genre: true })
  })

  it('ignores undeclared keys', () => {
    const params = new URLSearchParams('genre=Action&writer=Somebody')
    expect(parseFiltersParam(params, ['genre'])).toEqual({ genre: [{ value: 'Action', exclude: false }] })
  })

  it('writes groups replacing previous content', () => {
    const params = new URLSearchParams('genre=Stale&genre.mode=all&page=2')
    writeGroupParam(
      params,
      'genre',
      [
        { value: 'Action', exclude: false },
        { value: 'Horror', exclude: true },
      ],
      false,
    )
    expect(params.getAll('genre')).toEqual(['Action'])
    expect(params.getAll('genre-x')).toEqual(['Horror'])
    expect(params.get('genre.mode')).toBeNull()
    expect(params.get('page')).toBe('2')
  })

  it('clears every param of declared keys', () => {
    const params = new URLSearchParams('genre=A&genre-x=B&genre.mode=all&tag=T&page=2')
    clearFiltersParam(params, ['genre'])
    expect(params.get('genre')).toBeNull()
    expect(params.get('genre-x')).toBeNull()
    expect(params.get('genre.mode')).toBeNull()
    expect(params.get('tag')).toBe('T')
    expect(params.get('page')).toBe('2')
  })
})

describe('buildFilterConditions', () => {
  type Cond = { is?: string; isNot?: string; anyOf?: Cond[]; allOf?: Cond[] }
  const anyOf = (conditions: Cond[]): Cond => ({ anyOf: conditions })
  const allOf = (conditions: Cond[]): Cond => ({ allOf: conditions })
  const factories = {
    genre: (value: string, exclude: boolean): Cond => (exclude ? { isNot: value } : { is: value }),
  }

  it('wraps multiple includes in anyOf by default', () => {
    const result = buildFilterConditions(
      { genre: [{ value: 'A', exclude: false }, { value: 'B', exclude: false }] },
      {},
      factories,
      anyOf,
      allOf,
    )
    expect(result).toEqual([{ anyOf: [{ is: 'A' }, { is: 'B' }] }])
  })

  it('wraps multiple includes in allOf when mode is all', () => {
    const result = buildFilterConditions(
      { genre: [{ value: 'A', exclude: false }, { value: 'B', exclude: false }] },
      { genre: true },
      factories,
      anyOf,
      allOf,
    )
    expect(result).toEqual([{ allOf: [{ is: 'A' }, { is: 'B' }] }])
  })

  it('always allOfs excludes and ANDs them with the include part', () => {
    const result = buildFilterConditions(
      {
        genre: [
          { value: 'A', exclude: false },
          { value: 'X', exclude: true },
          { value: 'Y', exclude: true },
        ],
      },
      {},
      factories,
      anyOf,
      allOf,
    )
    expect(result).toEqual([{ is: 'A' }, { allOf: [{ isNot: 'X' }, { isNot: 'Y' }] }])
  })

  it('drops undefined factory results', () => {
    const dropping = { genre: (): undefined => undefined }
    const result = buildFilterConditions({ genre: [{ value: 'A', exclude: false }] }, {}, dropping, anyOf, allOf)
    expect(result).toEqual([])
  })
})

describe('filtersEmpty', () => {
  it('detects empty and non-empty states', () => {
    expect(filtersEmpty({})).toBe(true)
    expect(filtersEmpty({ genre: [] })).toBe(true)
    expect(filtersEmpty({ genre: [{ value: 'A', exclude: false }] })).toBe(false)
  })
})
