import { describe, expect, it } from 'vitest'

import { getPaginationItems } from './pagination'

describe('getPaginationItems', () => {
  it('returns empty array when totalPages <= 0', () => {
    expect(getPaginationItems(1, 0)).toEqual([])
    expect(getPaginationItems(1, -3)).toEqual([])
  })

  it('returns all pages when count fits without ellipsis', () => {
    expect(getPaginationItems(1, 1)).toEqual([1])
    expect(getPaginationItems(3, 5)).toEqual([1, 2, 3, 4, 5])
    expect(getPaginationItems(4, 7)).toEqual([1, 2, 3, 4, 5, 6, 7])
  })

  it('shows trailing ellipsis near the start', () => {
    expect(getPaginationItems(1, 10)).toEqual([1, 2, 3, 4, 5, 'end-ellipsis', 10])
    expect(getPaginationItems(3, 10)).toEqual([1, 2, 3, 4, 5, 'end-ellipsis', 10])
  })

  it('shows both ellipses in the middle', () => {
    expect(getPaginationItems(5, 10)).toEqual([1, 'start-ellipsis', 4, 5, 6, 'end-ellipsis', 10])
  })

  it('shows leading ellipsis near the end', () => {
    expect(getPaginationItems(9, 10)).toEqual([1, 'start-ellipsis', 6, 7, 8, 9, 10])
    expect(getPaginationItems(10, 10)).toEqual([1, 'start-ellipsis', 6, 7, 8, 9, 10])
  })

  it('clamps out-of-range page numbers', () => {
    expect(getPaginationItems(99, 10)).toEqual([1, 'start-ellipsis', 6, 7, 8, 9, 10])
    expect(getPaginationItems(0, 10)).toEqual([1, 2, 3, 4, 5, 'end-ellipsis', 10])
  })

  it('supports compact mobile window with siblingCount=0', () => {
    expect(getPaginationItems(1, 10, 0, 1)).toEqual([1, 2, 3, 'end-ellipsis', 10])
    expect(getPaginationItems(5, 10, 0, 1)).toEqual([1, 'start-ellipsis', 5, 'end-ellipsis', 10])
    expect(getPaginationItems(10, 10, 0, 1)).toEqual([1, 'start-ellipsis', 8, 9, 10])
  })
})
