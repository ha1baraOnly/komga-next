import type { PageLayout } from '@/lib/bookSpreads'
import type { ContinuousScale, PagedScale, ReaderBackground, ReaderDirection } from '@/stores/readerStore'

export const READER_DIRECTIONS: ReaderDirection[] = ['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT', 'VERTICAL', 'WEBTOON']
export const READER_BACKGROUNDS: ReaderBackground[] = ['black', 'gray', 'white']
export const PAGED_SCALES: PagedScale[] = ['screen', 'width', 'width-shrink-only', 'height', 'original']
export const CONTINUOUS_SCALES: ContinuousScale[] = ['width', 'original']
export const SIDE_PADDING_VALUES = [0, 5, 10, 15, 20, 25, 30, 35, 40]
export const PAGE_MARGIN_VALUES = [0, 5, 10, 15]
export const PAGE_LAYOUT_VALUES: PageLayout[] = ['single', 'double', 'double-no-cover']
