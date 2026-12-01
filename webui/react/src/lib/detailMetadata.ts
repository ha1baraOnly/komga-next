import type { AuthorDto, SeriesStatus } from '@/api/types'
import type { BadgeProps } from '@/components/ui/badge'
import { getBookFormat } from '@/lib/bookFormat'
import { AUTHOR_ROLES } from '@/lib/browseConditions'

export type DetailBadgeVariant = NonNullable<BadgeProps['variant']>

export function seriesStatusBadgeVariant(status: SeriesStatus): DetailBadgeVariant {
  switch (status) {
    case 'ENDED':
      return 'success'
    case 'ONGOING':
      return 'info'
    case 'HIATUS':
      return 'warning'
    case 'ABANDONED':
      return 'destructive'
    default:
      return 'muted'
  }
}

export function bookFormatBadgeVariant(media: { mediaType: string; epubIsKepub?: boolean }): {
  label: string
  variant: DetailBadgeVariant
} {
  const format = getBookFormat(media)
  switch (format.type) {
    case 'CBZ':
      return { label: format.type, variant: 'success' }
    case 'CBR':
      return { label: format.type, variant: 'info' }
    case 'PDF':
      return { label: format.type, variant: 'warning' }
    case 'EPUB':
    case 'KEPUB':
      return { label: format.type, variant: 'default' }
    default:
      return { label: format.type, variant: 'muted' }
  }
}

export function formatLanguageName(code: string, locale: string): string {
  try {
    return new Intl.DisplayNames([locale], { type: 'language' }).of(code) ?? code
  } catch {
    return code
  }
}

export function groupAndSortAuthors(authors: AuthorDto[]): [string, string[]][] {
  const map = new Map<string, Set<string>>()
  for (const author of authors) {
    const set = map.get(author.role) ?? new Set<string>()
    set.add(author.name)
    map.set(author.role, set)
  }
  const canonicalOrder = new Map<string, number>(AUTHOR_ROLES.map((role, index) => [role, index]))
  return [...map.entries()]
    .sort(([roleA], [roleB]) => {
      const orderA = canonicalOrder.get(roleA) ?? Number.MAX_SAFE_INTEGER
      const orderB = canonicalOrder.get(roleB) ?? Number.MAX_SAFE_INTEGER
      return orderA !== orderB ? orderA - orderB : roleA.localeCompare(roleB)
    })
    .map(([role, names]) => [role, [...names].sort((a, b) => a.localeCompare(b))])
}
