// Framework-agnostic page spread builder for the Divina reader.
export const PAGE_LAYOUTS = ['single', 'double', 'double-no-cover'] as const
export type PageLayout = (typeof PAGE_LAYOUTS)[number]

export interface SpreadPage {
  number: number
  url: string
  width?: number
  height?: number
  mediaType?: string
}

export const TRANSPARENT_PAGE = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7'

export function isPageLandscape(page: Pick<SpreadPage, 'width' | 'height'> | undefined): boolean {
  return (page?.width ?? 0) > (page?.height ?? 0)
}

export function buildSpreads<T extends SpreadPage>(pages: T[], pageLayout: PageLayout): T[][] {
  if (pages.length === 0) return []
  if (pageLayout === 'single') return pages.map(page => [page])

  const spreads: T[][] = []
  const remaining = [...pages]
  let lastPages: T[] | undefined

  if (pageLayout === 'double') {
    const firstPage = remaining.shift() as T
    if (isPageLandscape(firstPage)) spreads.push([firstPage])
    else spreads.push([createEmptyPage(firstPage), firstPage])
    if (remaining.length > 0) {
      const lastPage = remaining.pop() as T
      if (isPageLandscape(lastPage)) lastPages = [lastPage]
      else lastPages = [lastPage, createEmptyPage(lastPage)]
    }
  }

  while (remaining.length > 0) {
    const page = remaining.shift() as T
    if (isPageLandscape(page)) {
      spreads.push([page])
      continue
    }
    if (remaining.length > 0) {
      const next = remaining.shift() as T
      if (isPageLandscape(next)) {
        spreads.push([page, createEmptyPage(page)])
        spreads.push([next])
      } else {
        spreads.push([page, next])
      }
    } else {
      spreads.push([page, createEmptyPage(page)])
    }
  }

  if (lastPages) spreads.push(lastPages)
  return spreads
}

function createEmptyPage<T extends SpreadPage>(page: T): T {
  return { number: 0, url: TRANSPARENT_PAGE, width: page?.width || 20, height: page?.height || 30 } as T
}

/** Index of the spread containing a page number, or the clamped fallback index. */
export function toSpreadIndex(spreads: SpreadPage[][], page: number): number {
  if (spreads.length === 0) return 0
  const found = spreads.findIndex(spread => spread.some(item => item.number === page))
  if (found >= 0) return found
  return Math.min(Math.max(page - 1, 0), spreads.length - 1)
}
