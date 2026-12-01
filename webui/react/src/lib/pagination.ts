export type PaginationItem = number | 'start-ellipsis' | 'end-ellipsis'

export function getPaginationItems(
  currentPage: number,
  totalPages: number,
  siblingCount = 1,
  boundaryCount = 1,
): PaginationItem[] {
  if (totalPages <= 0) return []
  const clampedPage = Math.max(1, Math.min(currentPage, totalPages))
  const range = (start: number, end: number): number[] => {
    const length = end - start + 1
    return length > 0 ? Array.from({ length }, (_, idx) => start + idx) : []
  }

  const startPages = range(1, Math.min(boundaryCount, totalPages))
  const endPages = range(Math.max(totalPages - boundaryCount + 1, boundaryCount + 1), totalPages)

  const siblingsStart = Math.max(
    Math.min(clampedPage - siblingCount, totalPages - boundaryCount - siblingCount * 2 - 1),
    boundaryCount + 2,
  )
  const siblingsEnd = Math.min(
    Math.max(clampedPage + siblingCount, boundaryCount + siblingCount * 2 + 2),
    endPages.length > 0 ? endPages[0] - 2 : totalPages - 1,
  )

  const items: PaginationItem[] = [...startPages]

  if (siblingsStart > boundaryCount + 2) {
    items.push('start-ellipsis')
  } else if (boundaryCount + 1 < totalPages - boundaryCount) {
    items.push(boundaryCount + 1)
  }

  items.push(...range(siblingsStart, siblingsEnd))

  if (siblingsEnd < totalPages - boundaryCount - 1) {
    items.push('end-ellipsis')
  } else if (totalPages - boundaryCount > boundaryCount) {
    items.push(totalPages - boundaryCount)
  }

  items.push(...endPages)
  return items
}
