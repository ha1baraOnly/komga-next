import { memo, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { BookOpen, CheckCircle2, ChevronLeft, ChevronRight, Circle, Pencil } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink, useNavigate } from 'react-router'

import type { BookDto, CollectionDto, ReadListDto, SeriesDto } from '@/api/types'
import { MarqueeTitle } from '@/components/MarqueeTitle'
import { BookCardMenu } from '@/components/menus/BookCardMenu'
import { CollectionCardMenu } from '@/components/menus/CollectionCardMenu'
import { ReadListCardMenu } from '@/components/menus/ReadListCardMenu'
import { SeriesCardMenu } from '@/components/menus/SeriesCardMenu'
import { Progress } from '@/components/ui/progress'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useLongPress } from '@/hooks/useLongPress'
import { readRouteForBookMedia } from '@/lib/bookFormat'
import { getBookProgressRatio, getBookReadStatus, getSeriesProgressRatio } from '@/lib/bookProgress'
import { formatDate } from '@/lib/format'
import { translatePlural } from '@/lib/plural'
import { apiUrl } from '@/lib/urls'
import { cn } from '@/lib/utils'
import { useSelectionStore } from '@/stores/selectionStore'
import { useUiStore } from '@/stores/uiStore'

import { CardSharedDataProvider } from './CardSharedDataProvider'
import { useCardSharedData } from './cardSharedData'

export interface MediaCardProps {
  title: string
  subtitle?: ReactNode
  imageUrl: string
  to?: string
  unreadCount?: number
  progress?: number
  /** Deleted entities render the whole card grayed out instead of showing unavailable text. */
  unavailable?: boolean
  /** Small overlay in the cover's bottom-right corner, for example the page count. */
  cornerBadge?: ReactNode
  /** Upstream komga's unread tick for books: an orange corner dot without any number. */
  unread?: boolean
  selected?: boolean
  selectable?: boolean
  onSelectToggle?: () => void
  onEdit?: () => void
  /** Hover-revealed context menu at the cover's bottom-right, for example SeriesCardMenu. */
  menu?: ReactNode
  /** Hover-revealed read link centered on the cover, separate from details and corner actions. */
  readTo?: string
  tooltipTitle?: string
}

interface MediaCardVisualProps {
  title: string
  subtitle?: ReactNode
  imageUrl: string
  unreadCount?: number
  progress?: number
  unavailable: boolean
  cornerBadge?: ReactNode
  unread: boolean
  tooltipTitle?: string
  posterStretch: boolean
  blurUnread: boolean
}

const MediaCardVisual = memo(function MediaCardVisual({
  title,
  subtitle,
  imageUrl,
  unreadCount,
  progress,
  unavailable,
  cornerBadge,
  unread,
  tooltipTitle,
  posterStretch,
  blurUnread,
}: MediaCardVisualProps) {
  return (
    <>
      <div className="media-card-poster relative aspect-[2/3] overflow-hidden rounded-[14px] bg-popover shadow-(--komga-elevation-1) transition-[box-shadow,transform] duration-200 group-hover:-translate-y-0.5 group-hover:shadow-(--komga-elevation-2) motion-reduce:group-hover:translate-y-0">
        <img
          src={imageUrl}
          alt=""
          loading="lazy"
          decoding="async"
          className={cn(
            'block size-full transition-transform duration-200 group-hover:scale-[1.025] motion-reduce:group-hover:scale-100',
            posterStretch ? 'object-fill' : 'object-cover',
            blurUnread && (unreadCount ?? 0) > 0 && 'blur-[4px]',
          )}
        />
        {unread && (
          <div className="pointer-events-none absolute right-2.5 top-2.5 z-2 size-[11px] rounded-full bg-warning shadow-[0_0_0_2px_rgba(17,17,27,0.72),0_2px_6px_rgba(0,0,0,0.35)]" />
        )}
        {unreadCount !== undefined && unreadCount > 0 && (
          <div className="pointer-events-none absolute right-2 top-2 z-2 min-w-6 rounded-full bg-warning px-1.5 py-0.5 text-center text-[11.5px] font-bold leading-tight text-warning-foreground shadow-md">
            {unreadCount > 99 ? '99+' : unreadCount}
          </div>
        )}
        {cornerBadge && (
          <div className="pointer-events-none absolute bottom-2 right-2 z-2 rounded-full bg-(--komga-cover-scrim) px-2 py-0.5 text-[11px] font-semibold leading-normal text-white backdrop-blur-xs">
            {cornerBadge}
          </div>
        )}
        {progress !== undefined && progress > 0 && (
          <Progress
            aria-hidden="true"
            value={Math.round(progress * 100)}
            className="absolute inset-x-0 bottom-0 z-3 h-1 rounded-none bg-black/55"
          />
        )}
      </div>
      <div className="media-card-title flex items-baseline gap-1.5 px-1 pb-0.5 pt-2">
        <Tooltip delayDuration={600}>
          <TooltipTrigger asChild>
            <MarqueeTitle
              text={title}
              overflow={unavailable ? 'ellipsis' : 'scroll'}
              className="min-w-0 flex-1"
              textClassName="font-medium leading-snug text-foreground"
            />
          </TooltipTrigger>
          <TooltipContent>{tooltipTitle ?? title}</TooltipContent>
        </Tooltip>
        {subtitle && (
          <span className="max-w-[55%] shrink truncate text-xs text-muted-foreground">{subtitle}</span>
        )}
      </div>
    </>
  )
})

export const MediaCard = memo(function MediaCard({
  title,
  subtitle,
  imageUrl,
  to,
  unreadCount,
  progress,
  unavailable = false,
  cornerBadge,
  unread = false,
  selected = false,
  selectable = false,
  onSelectToggle,
  onEdit,
  menu,
  readTo,
  tooltipTitle,
}: MediaCardProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { posterPreferences } = useCardSharedData()
  const longPress = useLongPress({ onFire: onSelectToggle })

  const open = () => {
    if (longPress.consumeClickSuppression()) return
    if (selectable) {
      onSelectToggle?.()
      return
    }
    if (to) navigate(to)
  }

  return (
    <div className="group relative min-w-0">
      <div className={cn('rounded-[14px]', unavailable && 'opacity-55 grayscale')}>
        <button
          type="button"
          aria-pressed={selectable ? selected : undefined}
          onClick={open}
          onPointerDown={longPress.onPointerDown}
          onPointerMove={longPress.onPointerMove}
          onPointerUp={longPress.onPointerUp}
          onPointerCancel={longPress.onPointerCancel}
          onPointerLeave={longPress.onPointerLeave}
          onContextMenu={longPress.onContextMenu}
          className="relative block w-full cursor-pointer rounded-[14px] text-left outline-none select-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background"
        >
          <MediaCardVisual
            title={title}
            subtitle={subtitle}
            imageUrl={imageUrl}
            unreadCount={unreadCount}
            progress={progress}
            unavailable={unavailable}
            cornerBadge={cornerBadge}
            unread={unread}
            tooltipTitle={tooltipTitle}
            posterStretch={posterPreferences.stretch}
            blurUnread={posterPreferences.blurUnread}
          />
          {selected && (
            <div
              aria-hidden
              className="pointer-events-none absolute left-0 top-0 z-1 aspect-[2/3] w-full rounded-[14px] bg-primary/20 ring-2 ring-primary"
            />
          )}
        </button>
      </div>

      {readTo && !selectable && !unavailable && (
        <div className="pointer-events-none absolute left-0 top-0 z-3 flex aspect-[2/3] w-full items-center justify-center">
          <RouterLink
            to={readTo}
            aria-label={t('common.read')}
            onClick={(event) => event.stopPropagation()}
            className="pointer-events-none inline-flex size-11 items-center justify-center rounded-2xl bg-accent text-accent-foreground opacity-0 shadow-(--komga-elevation-3) transition-all duration-150 hover:scale-105 hover:bg-primary hover:text-primary-foreground focus-visible:pointer-events-auto focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring group-hover:pointer-events-auto group-hover:opacity-100 [@media(hover:none)]:pointer-events-auto [@media(hover:none)]:opacity-100 sm:size-[52px]"
          >
            <BookOpen className="size-6" />
          </RouterLink>
        </div>
      )}

      {onSelectToggle && (
        <button
          type="button"
          aria-label={t('a11y.toggle_selection')}
          aria-pressed={selected}
          onClick={(event) => {
            event.stopPropagation()
            onSelectToggle()
          }}
          className={cn(
            'absolute left-2 top-2 z-4 inline-flex size-7 cursor-pointer items-center justify-center rounded-full backdrop-blur-xs transition-opacity duration-150 outline-none focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring',
            selectable
              ? 'opacity-100'
              : 'pointer-events-none opacity-0 group-hover:pointer-events-auto group-hover:opacity-100 group-focus-within:pointer-events-auto group-focus-within:opacity-100 [@media(hover:none)]:pointer-events-auto [@media(hover:none)]:opacity-100',
            selected
              ? 'bg-primary text-primary-foreground hover:bg-primary/90'
              : 'bg-(--komga-cover-scrim) text-white hover:bg-(--komga-cover-scrim-hover)',
          )}
        >
          {selected ? <CheckCircle2 className="size-4" /> : <Circle className="size-4" />}
        </button>
      )}

      {onEdit && !selectable && (
        <button
          type="button"
          aria-label="edit"
          onClick={(event) => {
            event.stopPropagation()
            onEdit()
          }}
          className="absolute bottom-[42px] left-2 z-4 inline-flex size-7 cursor-pointer items-center justify-center rounded-full bg-(--komga-cover-scrim) text-white opacity-0 backdrop-blur-xs transition-opacity duration-150 hover:bg-(--komga-cover-scrim-hover) focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring group-hover:opacity-100 group-focus-within:opacity-100 [@media(hover:none)]:opacity-100"
        >
          <Pencil className="size-3.5" />
        </button>
      )}

      {menu && !selectable && (
        <div className="absolute bottom-[42px] right-2 z-4 opacity-0 transition-opacity duration-150 group-hover:opacity-100 group-focus-within:opacity-100 [@media(hover:none)]:opacity-100">
          {menu}
        </div>
      )}
    </div>
  )
})

export function ItemGrid({ children }: { children: ReactNode }) {
  return (
    <CardSharedDataProvider>
      <div className="grid grid-cols-[repeat(auto-fill,minmax(112px,1fr))] gap-3 sm:grid-cols-[repeat(auto-fill,minmax(152px,1fr))] md:gap-4.5">
        {children}
      </div>
    </CardSharedDataProvider>
  )
}

function ShelfScrollButton({ direction, onClick }: { direction: -1 | 1; onClick: () => void }) {
  const { t } = useTranslation()
  const label = direction === -1 ? t('common.scroll_left') : t('common.scroll_right')
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className={cn(
        'absolute top-[35%] z-2 inline-flex size-8 cursor-pointer items-center justify-center rounded-full bg-popover text-popover-foreground opacity-0 shadow-(--komga-elevation-2) transition-all duration-150 hover:scale-105 hover:bg-accent focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring group-hover/shelf:opacity-100 [@media(hover:none)]:hidden',
        direction === -1 ? 'left-1.5' : 'right-1.5',
      )}
    >
      {direction === -1 ? <ChevronLeft className="size-5" /> : <ChevronRight className="size-5" />}
    </button>
  )
}

export function HorizontalShelf({ children, onNearEnd }: { children: ReactNode; onNearEnd?: () => void }) {
  const scrollRef = useRef<HTMLDivElement>(null)
  const [canScrollLeft, setCanScrollLeft] = useState(false)
  const [canScrollRight, setCanScrollRight] = useState(false)

  const updateScrollState = useCallback(() => {
    const el = scrollRef.current
    if (!el) return
    setCanScrollLeft(el.scrollLeft > 4)
    setCanScrollRight(el.scrollLeft + el.clientWidth < el.scrollWidth - 4)
    if (onNearEnd && el.scrollWidth > 0 && (el.scrollLeft + el.clientWidth) / el.scrollWidth > 0.95) {
      onNearEnd()
    }
  }, [onNearEnd])

  useEffect(() => {
    updateScrollState()
    const el = scrollRef.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(updateScrollState)
    observer.observe(el)
    return () => observer.disconnect()
  }, [updateScrollState, children])

  const scrollShelf = (direction: -1 | 1) => {
    const el = scrollRef.current
    if (!el) return
    el.scrollBy({ left: direction * el.clientWidth * 0.85, behavior: 'smooth' })
  }

  return (
    <CardSharedDataProvider>
      <div className="group/shelf relative">
        <div
          ref={scrollRef}
          onScroll={updateScrollState}
          className="flex gap-3 overflow-x-auto pb-2.5 pt-1 sm:gap-4.5 [&>*]:w-[132px] [&>*]:shrink-0 [&>*]:min-w-0 sm:[&>*]:w-[156px]"
        >
          {children}
        </div>
        {canScrollLeft && <ShelfScrollButton direction={-1} onClick={() => scrollShelf(-1)} />}
        {canScrollRight && <ShelfScrollButton direction={1} onClick={() => scrollShelf(1)} />}
      </div>
    </CardSharedDataProvider>
  )
}

function useCardSelection(selectionKey: string | undefined, id: string) {
  const selectable = useSelectionStore((state) =>
    selectionKey ? Boolean(state.selecting[selectionKey]) || (state.ids[selectionKey]?.length ?? 0) > 0 : false,
  )
  const selected = useSelectionStore((state) =>
    selectionKey ? (state.ids[selectionKey]?.includes(id) ?? false) : false,
  )
  const toggle = useSelectionStore((state) => state.toggle)
  const onSelectToggle = useCallback(() => {
    if (selectionKey) toggle(selectionKey, id)
  }, [selectionKey, toggle, id])
  return selectionKey
    ? { selectable, selected, onSelectToggle }
    : { selectable: false, selected: false, onSelectToggle: undefined }
}

interface CardWrapperProps {
  series: SeriesDto
  selectionKey?: string
  onEdit?: (series: SeriesDto) => void
}

export const SeriesCard = memo(function SeriesCard({ series, selectionKey, onEdit }: CardWrapperProps) {
  const { t } = useTranslation()
  const selection = useCardSelection(selectionKey, series.id)
  const handleEdit = useCallback(() => onEdit?.(series), [onEdit, series])
  const menu = useMemo(() => <SeriesCardMenu series={series} />, [series])
  return (
    <MediaCard
      title={series.metadata.title}
      subtitle={series.oneshot ? t('common.oneshot') : undefined}
      imageUrl={apiUrl(`/api/v1/series/${series.id}/thumbnail`)}
      to={series.oneshot ? `/oneshots/${series.id}` : `/series/${series.id}`}
      unavailable={series.deleted}
      cornerBadge={!series.oneshot && series.booksCount > 0 ? String(series.booksCount) : undefined}
      unreadCount={series.booksUnreadCount}
      progress={getSeriesProgressRatio(series)}
      selectable={selection.selectable}
      selected={selection.selected}
      onSelectToggle={selection.onSelectToggle}
      onEdit={onEdit ? handleEdit : undefined}
      menu={menu}
    />
  )
})

export type BookCardContext = 'releaseDate' | 'dateAdded' | 'dateUpdated' | 'readDate' | 'fileSize' | 'pages'

interface BookCardProps {
  book: BookDto
  context?: BookCardContext
  to?: string
  selectionKey?: string
  onEdit?: (book: BookDto) => void
}

export const BookCard = memo(function BookCard({ book, context = 'pages', to, selectionKey, onEdit }: BookCardProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const { user } = useCardSharedData()
  const selection = useCardSelection(selectionKey, book.id)
  const handleEdit = useCallback(() => onEdit?.(book), [onEdit, book])
  const menu = useMemo(() => <BookCardMenu book={book} />, [book])
  const status = getBookReadStatus(book)

  let text: string | undefined
  switch (context) {
    case 'releaseDate':
      text = book.metadata.releaseDate ? formatDate(book.metadata.releaseDate, locale) : t('book_card.no_release_date')
      break
    case 'dateAdded':
      text = formatDate(book.created, locale)
      break
    case 'dateUpdated':
      text = formatDate(book.lastModified, locale)
      break
    case 'readDate':
      text = book.readProgress?.readDate ? formatDate(book.readProgress.readDate, locale) : t('book_card.unread')
      break
    case 'fileSize':
      text = book.size
      break
    default:
      text = undefined
  }
  const subtitle: ReactNode = text
  const pagesBadge = book.media.pagesCount > 0 ? String(book.media.pagesCount) : undefined
  const detailTo = to ?? (book.oneshot ? `/oneshots/${book.seriesId}` : `/books/${book.id}`)
  const detailQueryStart = detailTo.indexOf('?')
  const readerQuery = detailQueryStart >= 0 ? detailTo.slice(detailQueryStart) : ''
  const canRead = book.media.status === 'READY' && !book.deleted && (user?.roles.includes('PAGE_STREAMING') ?? false)
  const readTo = canRead ? `${readRouteForBookMedia(book.id, book.media)}${readerQuery}` : undefined

  return (
    <MediaCard
      title={book.oneshot ? book.metadata.title : `${book.metadata.number} - ${book.metadata.title}`}
      subtitle={subtitle}
      tooltipTitle={book.metadata.title}
      imageUrl={apiUrl(`/api/v1/books/${book.id}/thumbnail`)}
      to={detailTo}
      readTo={readTo}
      unavailable={book.deleted}
      cornerBadge={pagesBadge}
      unread={status === 'UNREAD'}
      progress={getBookProgressRatio(book)}
      selectable={selection.selectable}
      selected={selection.selected}
      onSelectToggle={selection.onSelectToggle}
      onEdit={onEdit ? handleEdit : undefined}
      menu={menu}
    />
  )
})

interface CollectionCardProps {
  collection: CollectionDto
  selectionKey?: string
  onEdit?: () => void
}

export const CollectionCard = memo(function CollectionCard({ collection, selectionKey, onEdit }: CollectionCardProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const selection = useCardSelection(selectionKey, collection.id)
  const menu = useMemo(() => <CollectionCardMenu collection={collection} />, [collection])
  return (
    <MediaCard
      title={collection.name}
      subtitle={translatePlural(t, locale, 'dialog.add_to_collection.card_collection_subtitle', collection.seriesIds.length)}
      imageUrl={apiUrl(`/api/v1/collections/${collection.id}/thumbnail`)}
      to={`/collections/${collection.id}`}
      selectable={selection.selectable}
      selected={selection.selected}
      onSelectToggle={selection.onSelectToggle}
      onEdit={onEdit}
      menu={menu}
    />
  )
})

interface ReadListCardProps {
  readList: ReadListDto
  selectionKey?: string
  onEdit?: () => void
}

export const ReadListCard = memo(function ReadListCard({ readList, selectionKey, onEdit }: ReadListCardProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const selection = useCardSelection(selectionKey, readList.id)
  const menu = useMemo(() => <ReadListCardMenu readList={readList} />, [readList])
  return (
    <MediaCard
      title={readList.name}
      subtitle={translatePlural(t, locale, 'dialog.add_to_readlist.card_readlist_subtitle', readList.bookIds.length)}
      imageUrl={apiUrl(`/api/v1/readlists/${readList.id}/thumbnail`)}
      to={`/readlists/${readList.id}`}
      selectable={selection.selectable}
      selected={selection.selected}
      onSelectToggle={selection.onSelectToggle}
      onEdit={onEdit}
      menu={menu}
    />
  )
})
