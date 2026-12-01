import { describe, expect, it } from 'vitest'

import { dragTargetIndex, moveItem, rowShift } from './dragSort'

describe('moveItem', () => {
  const items = ['a', 'b', 'c', 'd']

  it('moves forward shifting middle rows up', () => {
    expect(moveItem(items, 0, 2)).toEqual(['b', 'c', 'a', 'd'])
  })

  it('moves backward shifting middle rows down', () => {
    expect(moveItem(items, 3, 1)).toEqual(['a', 'd', 'b', 'c'])
  })

  it('is a no-op for same index or out-of-range source', () => {
    expect(moveItem(items, 1, 1)).toEqual(items)
    expect(moveItem(items, -1, 2)).toEqual(items)
    expect(moveItem(items, 4, 2)).toEqual(items)
  })

  it('clamps the target into range', () => {
    expect(moveItem(items, 0, 99)).toEqual(['b', 'c', 'd', 'a'])
    expect(moveItem(items, 3, -5)).toEqual(['d', 'a', 'b', 'c'])
  })
})

describe('dragTargetIndex', () => {
  it('rounds to the nearest row boundary', () => {
    expect(dragTargetIndex(1, 0, 48, 5)).toBe(1)
    expect(dragTargetIndex(1, 20, 48, 5)).toBe(1)
    expect(dragTargetIndex(1, 25, 48, 5)).toBe(2)
    expect(dragTargetIndex(1, -30, 48, 5)).toBe(0)
  })

  it('clamps to the list bounds', () => {
    expect(dragTargetIndex(0, -200, 48, 5)).toBe(0)
    expect(dragTargetIndex(4, 500, 48, 5)).toBe(4)
  })

  it('degenerate input stays at source', () => {
    expect(dragTargetIndex(2, 100, 0, 5)).toBe(2)
    expect(dragTargetIndex(2, 100, 48, 0)).toBe(2)
  })
})

describe('rowShift', () => {
  it('shifts rows between source and target when dragging down', () => {
    expect(rowShift(0, 1, 3)).toBe(0)
    expect(rowShift(2, 1, 3)).toBe(-1)
    expect(rowShift(3, 1, 3)).toBe(-1)
    expect(rowShift(4, 1, 3)).toBe(0)
  })

  it('shifts rows between target and source when dragging up', () => {
    expect(rowShift(0, 3, 1)).toBe(0)
    expect(rowShift(1, 3, 1)).toBe(1)
    expect(rowShift(2, 3, 1)).toBe(1)
    expect(rowShift(3, 3, 1)).toBe(0)
  })

  it('no shift when target equals source', () => {
    expect(rowShift(2, 1, 1)).toBe(0)
  })
})
