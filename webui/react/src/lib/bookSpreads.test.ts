import { describe, expect, test } from 'vitest'

import { buildSpreads, toSpreadIndex, type SpreadPage } from './bookSpreads'

const pages = (numbers: number[]): SpreadPage[] => numbers.map(number => ({ number, url: String(number) }))

describe('single page', () => {
  test('no pages yields no spreads', () => {
    expect(buildSpreads([], 'single')).toHaveLength(0)
  })

  test('one page yields one single-page spread', () => {
    const spreads = buildSpreads(pages([1]), 'single')
    expect(spreads).toHaveLength(1)
    expect(spreads[0].map(page => page.number)).toEqual([1])
  })
})

describe('double pages', () => {
  test('no pages yields no spreads', () => {
    expect(buildSpreads([], 'double')).toHaveLength(0)
  })

  test('single page gets an empty left cover page', () => {
    const spreads = buildSpreads(pages([1]), 'double')
    expect(spreads).toHaveLength(1)
    expect(spreads[0].map(page => page.number)).toEqual([0, 1])
  })

  test('even page count produces cover and tail spreads', () => {
    const spreads = buildSpreads(pages([1, 2, 3, 4, 5, 6]), 'double')
    expect(spreads.map(spread => spread.map(page => page.number))).toEqual([
      [0, 1], [2, 3], [4, 5], [6, 0],
    ])
  })

  test('odd page count pads the last spread', () => {
    const spreads = buildSpreads(pages([1, 2, 3, 4, 5]), 'double')
    expect(spreads.map(spread => spread.map(page => page.number))).toEqual([
      [0, 1], [2, 3], [4, 0], [5, 0],
    ])
  })

  test('landscape pages occupy a full spread', () => {
    const input: SpreadPage[] = [
      { number: 1, url: '1', width: 100, height: 200 },
      { number: 2, url: '2', width: 300, height: 200 },
      { number: 3, url: '3', width: 100, height: 200 },
    ]
    const spreads = buildSpreads(input, 'double')
    expect(spreads.map(spread => spread.map(page => page.number))).toEqual([[0, 1], [2], [3, 0]])
  })
})

describe('double pages no cover', () => {
  test('no pages yields no spreads', () => {
    expect(buildSpreads([], 'double-no-cover')).toHaveLength(0)
  })

  test('page one starts the first spread without a cover offset', () => {
    const spreads = buildSpreads(pages([1]), 'double-no-cover')
    expect(spreads).toHaveLength(1)
    expect(spreads[0].map(page => page.number)).toEqual([1, 0])
  })

  test('pages pair from page one', () => {
    const spreads = buildSpreads(pages([1, 2, 3]), 'double-no-cover')
    expect(spreads.map(spread => spread.map(page => page.number))).toEqual([[1, 2], [3, 0]])
  })
})

describe('toSpreadIndex', () => {
  test('finds the spread containing the page', () => {
    const spreads = buildSpreads(pages([1, 2, 3, 4]), 'double')
    expect(toSpreadIndex(spreads, 1)).toBe(0)
    expect(toSpreadIndex(spreads, 2)).toBe(1)
    expect(toSpreadIndex(spreads, 4)).toBe(2)
  })

  test('clamps out-of-range pages', () => {
    const spreads = buildSpreads(pages([1, 2, 3, 4]), 'single')
    expect(toSpreadIndex(spreads, 99)).toBe(3)
    expect(toSpreadIndex(spreads, 0)).toBe(0)
    expect(toSpreadIndex([], 5)).toBe(0)
  })
})
