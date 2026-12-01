import type { BookDto } from '@/api/types'

export type BookReadStatus = 'UNREAD' | 'IN_PROGRESS' | 'READ'

export function getBookReadStatus(book: Pick<BookDto, 'readProgress'>): BookReadStatus {
  if (book.readProgress?.completed) return 'READ'
  if ((book.readProgress?.page ?? 0) > 0) return 'IN_PROGRESS'
  return 'UNREAD'
}

export function getBookProgressRatio(book: Pick<BookDto, 'readProgress' | 'media'>): number {
  const page = book.readProgress?.page ?? 0
  const pages = book.media.pagesCount
  if (book.readProgress?.completed) return 1
  if (!pages || page <= 0) return 0
  return Math.min(1, page / pages)
}

export function getSeriesProgressRatio(series: {
  booksCount: number
  booksReadCount: number
  booksInProgressCount: number
}): number {
  if (series.booksCount <= 0) return 0
  return Math.min(1, series.booksReadCount / series.booksCount)
}
