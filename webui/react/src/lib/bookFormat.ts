// Reading-route selection by media type, mirroring the legacy
// `getBookReadRouteFromMedia` contract: fixed-layout image-only EPUBs read through
// the Divina page pipeline, other EPUBs through the Readium reader.
import type { MediaDto } from '@/api/types'

export interface BookFormat {
  type: string
  color: string
}

interface MediaFormatSource {
  mediaType: string
  epubIsKepub?: boolean
}

/**
 * Mirrors legacy getBookFormatFromMedia: display label + accent color per
 * container type. Accepts the upstream canonical media types plus the
 * divergent types this backend historically stores (tracked as a separate
 * backend finding), so already-scanned libraries still render proper labels.
 */
export function getBookFormat(media: MediaFormatSource): BookFormat {
  switch (media.mediaType) {
    case 'application/x-rar-compressed':
    case 'application/x-rar-compressed; version=4':
    case 'application/vnd.rar':
    case 'application/vnd.comicbook-rar':
    case 'application/vnd.comicbook+rar':
      return { type: 'CBR', color: '#03A9F4' }
    case 'application/zip':
    case 'application/vnd.comicbook+zip':
      return { type: 'CBZ', color: '#4CAF50' }
    case 'application/pdf':
      return { type: 'PDF', color: '#FF5722' }
    case 'application/epub+zip':
    case 'application/epub':
      return media.epubIsKepub ? { type: 'KEPUB', color: '#ff5ab1' } : { type: 'EPUB', color: '#ff5ab1' }
    case 'application/x-rar-compressed; version=5':
      return { type: 'RAR5', color: '#000000' }
    default:
      return { type: media.mediaType, color: '#000000' }
  }
}

export function readRouteForBookMedia(bookId: string, media: MediaDto | undefined): string {
  if (media?.mediaProfile === 'EPUB' && !media.epubDivinaCompatible) return `/read-epub/${bookId}`
  return `/read/${bookId}`
}
