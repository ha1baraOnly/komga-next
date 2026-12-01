import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  ArrowLeft,
  Download,
  EyeOff,
  HelpCircle,
  Image,
  LayoutGrid,
  Maximize,
  Minimize,
  MoreVertical,
  Pause,
  Play,
  Settings,
  Timer,
  Trash2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { useMe } from '@/api/authHooks'
import { deleteBookFile, getBook, uploadBookThumbnail } from '@/api/books'
import { useBook, useBookPages } from '@/api/bookHooks'
import { useReadList } from '@/api/collectionHooks'
import { uploadReadListThumbnail } from '@/api/readlists'
import { uploadSeriesThumbnail } from '@/api/series'
import { useSeries } from '@/api/seriesHooks'
import type { BookDto, ReadingDirection } from '@/api/types'
import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { EmptyState } from '@/components/EmptyState'
import { ThumbnailExplorerDialog } from '@/components/ThumbnailExplorerDialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { errorMessage } from '@/lib/errors'
import { escapeHtml } from '@/lib/html'
import { buildSpreads, toSpreadIndex, type SpreadPage } from '@/lib/bookSpreads'
import { readRouteForBookMedia } from '@/lib/bookFormat'
import { DivinaPageIntent, isReaderNavigationKey } from '@/lib/divinaPageIntent'
import { isRandomNextBookMode, type ReaderNextBookMode } from '@/lib/readerNextBook'
import { bookPageUrl } from '@/lib/urls'
import { useReaderStore, type ReaderDirection } from '@/stores/readerStore'

import { AutoReadSettingsDialog } from './AutoReadSettingsDialog'
import { ContinuousView, type ScrollRequest } from './ContinuousView'
import { ReaderNavBar } from './ReaderNavBar'
import { detectReaderImageSupport } from './imageSupport'
import { PagedView } from './PagedView'
import { ReaderMarqueeTitle } from './ReaderMarqueeTitle'
import {
  exitReaderFullscreen,
  getReaderFullscreenElement,
  readerFullscreenEnabled,
  requestReaderFullscreen,
} from './readerFullscreen'
import {
  downloadUrlAsFile,
  fetchFileFromUrl,
  resizeImageFile,
  withOriginalContentNegotiation,
} from './readerFiles'
import { ReaderSettingsDrawer, type ReaderSettingsPatch } from './ReaderSettingsDrawer'
import {
  CONTINUOUS_SCALES,
  PAGE_MARGIN_VALUES,
  PAGED_SCALES,
  SIDE_PADDING_VALUES,
} from './readerSettingsOptions'
import { ShortcutHelpDialog, type ReaderShortcutHelpCategory, type ReaderShortcutHelpItem } from './ShortcutHelpDialog'
import { useDivinaProgress } from './useDivinaProgress'
import { useReaderSiblings } from './useReaderSiblings'

const BASE_MEDIA_TYPES = ['image/jpeg', 'image/png', 'image/gif']
const FEATURE_MEDIA_TYPES = {
  webp: 'image/webp',
  jxl: 'image/jxl',
  avif: 'image/avif',
} as const
const DIRECTIONS: ReaderDirection[] = ['LEFT_TO_RIGHT', 'RIGHT_TO_LEFT', 'VERTICAL', 'WEBTOON']
const JUMP_CONFIRMATION_MS = 3000

type ReaderContext = { origin: 'READLIST'; id: string } | undefined

function pageUrl(bookId: string, page: number, mediaType: string, supportedMediaTypes: string[]): string {
  return supportedMediaTypes.includes(mediaType)
    ? bookPageUrl(bookId, page)
    : bookPageUrl(bookId, page, 'jpeg')
}

function lastVisiblePage(spread: SpreadPage[] | undefined, fallback: number): number {
  const visible = (spread ?? []).filter(item => item.number > 0)
  return visible.length > 0 ? visible[visible.length - 1].number : fallback
}

function readContext(search: string): ReaderContext {
  const params = new URLSearchParams(search)
  const origin = params.get('context')
  const id = params.get('contextId')
  return origin === 'READLIST' && id ? { origin: 'READLIST', id } : undefined
}

function readerQuery(context: ReaderContext, incognito: boolean): string {
  const params = new URLSearchParams()
  if (context) {
    params.set('context', context.origin)
    params.set('contextId', context.id)
  }
  if (incognito) params.set('incognito', 'true')
  const serialized = params.toString()
  return serialized ? `?${serialized}` : ''
}

function bookTitleCompact(book: BookDto, seriesTitle?: string): string {
  const bookTitle = book.metadata.title
  const series = seriesTitle ?? book.seriesTitle
  if (!series || bookTitle.toLowerCase().includes(series.toLowerCase())) return bookTitle
  return book.oneshot ? `${series} - ${bookTitle}` : `${series} - ${book.metadata.number} - ${bookTitle}`
}

function shortcut(display: string, descriptionKey: string): ReaderShortcutHelpItem {
  return { display, descriptionKey }
}

function setNotice(message: string | null) {
  if (message) toast(message)
}

export function DivinaReader() {
  const { t } = useTranslation()
  const { bookId = '' } = useParams()
  const location = useLocation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: user } = useMe()
  const book = useBook(bookId)
  const series = useSeries(book.data?.seriesId)
  const pagesQuery = useBookPages(bookId)
  const settings = useReaderStore()

  const context = useMemo(() => readContext(location.search), [location.search])
  const contextReadList = Boolean(context)
  const readList = useReadList(context?.id)
  const incognito = useMemo(
    () => new URLSearchParams(location.search).get('incognito') === 'true',
    [location.search],
  )
  const progress = useDivinaProgress(bookId, user?.id, incognito)
  const reportPageRef = useRef(progress.reportPage)
  reportPageRef.current = progress.reportPage
  const [pageIntent] = useState(() => new DivinaPageIntent(next => reportPageRef.current(next)))
  const siblings = useReaderSiblings({
    book: book.data,
    readListId: context?.id,
    nextBookMode: settings.nextBookMode,
  })

  const [supportedMediaTypes, setSupportedMediaTypes] = useState<string[]>(BASE_MEDIA_TYPES)
  const [page, setPage] = useState(1)
  const [directionOverride, setDirectionOverride] = useState<ReadingDirection | null>(null)
  const [showToolbars, setShowToolbars] = useState(true)
  const [showSettings, setShowSettings] = useState(false)
  const [showExplorer, setShowExplorer] = useState(false)
  const [showHelp, setShowHelp] = useState(false)
  const [showAutoReadSettings, setShowAutoReadSettings] = useState(false)
  const [autoReadActive, setAutoReadActive] = useState(false)
  const [autoReadSuspended, setAutoReadSuspended] = useState(false)
  const [confirmDeleteBook, setConfirmDeleteBook] = useState(false)
  const [deletingBook, setDeletingBook] = useState(false)
  const [mediaActionBusy, setMediaActionBusy] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [jumpToNextBook, setJumpToNextBook] = useState(false)
  const [jumpToPreviousBook, setJumpToPreviousBook] = useState(false)
  const [fullscreen, setFullscreen] = useState(false)
  const [scrollRequest, setScrollRequest] = useState<ScrollRequest | undefined>(undefined)

  const [pageApplied, setPageApplied] = useState(false)
  const [previousBookId, setPreviousBookId] = useState(bookId)
  const appliedSetupRef = useRef<number | null>(null)
  const userChangedDirectionRef = useRef(false)
  const scrollRequestIdRef = useRef(0)
  const touchRef = useRef<{ x: number; y: number } | null>(null)
  const searchRef = useRef(location.search)
  const goNextRef = useRef<() => void>(() => undefined)
  const handleAutoReadEndRef = useRef<() => void>(() => undefined)
  const navigationContextRef = useRef({ bookId, mode: settings.nextBookMode, path: location.pathname, search: location.search })
  searchRef.current = location.search

  // Route params do not remount this component when moving between books. Reset the
  // restoration gate during render so a cached next book cannot paint the previous
  // book's page for one frame. Auto-read itself stays active across books.
  if (previousBookId !== bookId) {
    setPreviousBookId(bookId)
    setPageApplied(false)
    setJumpToNextBook(false)
    setJumpToPreviousBook(false)
    setAutoReadSuspended(true)
    setDirectionOverride(null)
  }

  useEffect(() => {
    navigationContextRef.current = { bookId, mode: settings.nextBookMode, path: location.pathname, search: location.search }
  }, [bookId, settings.nextBookMode, location.pathname, location.search])

  const direction = directionOverride ?? settings.readingDirection
  const effectiveWebtoon = direction === 'WEBTOON'
  const background =
    settings.backgroundColor === 'white' ? '#ffffff' : settings.backgroundColor === 'gray' ? '#212121' : '#000000'
  const foreground = settings.backgroundColor === 'white' ? '#000000' : '#ffffff'
  const title = book.data ? bookTitleCompact(book.data, series.data?.metadata.title) : ''
  const isAdmin = user?.roles.includes('ADMIN') ?? false
  const fullscreenEnabled = typeof document !== 'undefined' && readerFullscreenEnabled()

  const pages = useMemo<SpreadPage[]>(() => (pagesQuery.data ?? []).map(pageDto => ({
    number: pageDto.number,
    url: pageUrl(bookId, pageDto.number, pageDto.mediaType, supportedMediaTypes),
    width: pageDto.width,
    height: pageDto.height,
    mediaType: pageDto.mediaType,
  })), [pagesQuery.data, bookId, supportedMediaTypes])

  const spreads = useMemo(() => buildSpreads(pages, settings.pageLayout), [pages, settings.pageLayout])
  const currentPage = pages[page - 1]
  const currentPageDto = pagesQuery.data?.find(item => item.number === page)
  const siblingNext = siblings.next.data ?? undefined
  const siblingPrevious = siblings.previous.data ?? undefined

  useEffect(() => {
    let cancelled = false
    void detectReaderImageSupport().then(features => {
      if (cancelled) return
      setSupportedMediaTypes([
        ...BASE_MEDIA_TYPES,
        ...features.map(feature => FEATURE_MEDIA_TYPES[feature]),
      ])
    })
    return () => { cancelled = true }
  }, [])

  const isCurrentReader = useCallback((source: { bookId: string; mode: ReaderNextBookMode; path: string; search: string }) => {
    const current = navigationContextRef.current
    return current.bookId === source.bookId
      && current.mode === source.mode
      && current.path === source.path
      && current.search === source.search
  }, [])

  const closeReader = useCallback(async () => {
    await progress.flush()
    const query = readerQuery(context, false)
    if (book.data) {
      navigate((book.data.oneshot
        ? `/oneshots/${book.data.seriesId}`
        : `/books/${book.data.id}`) + query)
    } else {
      navigate('/')
    }
  }, [progress, book.data, navigate, context])

  const openSiblingBook = useCallback(async (target: BookDto) => {
    const source = { ...navigationContextRef.current }
    await progress.flush()
    const fullTarget = target.media?.mediaProfile ? target : await getBook(target.id)
    if (!isCurrentReader(source)) return
    setJumpToNextBook(false)
    setJumpToPreviousBook(false)
    navigate(readRouteForBookMedia(fullTarget.id, fullTarget.media) + readerQuery(context, incognito))
  }, [progress, isCurrentReader, navigate, context, incognito])

  const nextBook = useCallback(async () => {
    let target = siblings.next.data ?? undefined
    if (!target && (siblings.next.data === undefined || (!contextReadList && isRandomNextBookMode(settings.nextBookMode)))) {
      const refreshed = await siblings.next.refetch()
      target = refreshed.data ?? undefined
    }

    if (!target) {
      await closeReader()
      return
    }
    await openSiblingBook(target)
  }, [siblings.next, contextReadList, settings.nextBookMode, closeReader, openSiblingBook])

  const previousBook = useCallback(async () => {
    if (!siblingPrevious) return
    await openSiblingBook(siblingPrevious)
  }, [siblingPrevious, openSiblingBook])

  const jumpToNext = useCallback(() => {
    if (autoReadActive) {
      handleAutoReadEndRef.current()
      return
    }
    if (jumpToNextBook) {
      setJumpToNextBook(false)
      void nextBook()
    } else {
      setJumpToNextBook(true)
    }
  }, [autoReadActive, jumpToNextBook, nextBook])

  const jumpToPrevious = useCallback(() => {
    if (jumpToPreviousBook) {
      setJumpToPreviousBook(false)
      void previousBook()
    } else {
      setJumpToPreviousBook(true)
    }
  }, [jumpToPreviousBook, previousBook])

  const requestScrollPage = useCallback((target: number) => {
    pageIntent.suppressProgrammaticScroll()
    scrollRequestIdRef.current += 1
    setScrollRequest({ kind: 'page', page: target, id: scrollRequestIdRef.current })
  }, [pageIntent])

  const goToPage = useCallback((target: number) => {
    if (!pageApplied || pages.length === 0) return
    const clamped = Math.min(Math.max(Math.round(target), 1), pages.length)
    setPage(pageIntent.navigate(clamped, effectiveWebtoon))
    if (effectiveWebtoon) requestScrollPage(clamped)
  }, [pageApplied, pages.length, pageIntent, effectiveWebtoon, requestScrollPage])

  const handleContinuousPageChange = useCallback((next: number) => {
    if (!pageApplied) return
    const intent = pageIntent.scroll(next)
    if (intent !== undefined) setPage(intent)
  }, [pageApplied, pageIntent])

  const handleContinuousUserScroll = useCallback(() => {
    pageIntent.beginUserScroll()
  }, [pageIntent])

  const goNext = useCallback(() => {
    if (pages.length === 0) return
    if (effectiveWebtoon) {
      scrollRequestIdRef.current += 1
      setScrollRequest({ kind: 'step', delta: 1, id: scrollRequestIdRef.current })
      return
    }
    const index = toSpreadIndex(spreads, page)
    const next = spreads[index + 1]
    if (next) goToPage(lastVisiblePage(next, page))
    else jumpToNext()
  }, [pages.length, effectiveWebtoon, spreads, page, goToPage, jumpToNext])

  const goPrevious = useCallback(() => {
    if (pages.length === 0) return
    if (effectiveWebtoon) {
      scrollRequestIdRef.current += 1
      setScrollRequest({ kind: 'step', delta: -1, id: scrollRequestIdRef.current })
      return
    }
    const index = toSpreadIndex(spreads, page)
    const previous = spreads[index - 1]
    if (previous) goToPage(lastVisiblePage(previous, page))
    else jumpToPrevious()
  }, [pages.length, effectiveWebtoon, spreads, page, goToPage, jumpToPrevious])

  const goToFirst = useCallback(() => goToPage(1), [goToPage])
  const goToLast = useCallback(() => goToPage(pages.length), [goToPage, pages.length])

  useEffect(() => {
    goNextRef.current = goNext
  }, [goNext])

  const handleAutoReadEnd = useCallback(() => {
    if (!autoReadActive || autoReadSuspended) return
    if (settings.autoRead.autoNext) {
      setAutoReadSuspended(true)
      void nextBook()
    } else {
      setAutoReadActive(false)
      setJumpToNextBook(true)
    }
  }, [autoReadActive, autoReadSuspended, settings.autoRead.autoNext, nextBook])

  useEffect(() => {
    handleAutoReadEndRef.current = handleAutoReadEnd
  }, [handleAutoReadEnd])

  useEffect(() => {
    if (!autoReadActive || autoReadSuspended) return
    let cancelled = false
    let timer: number
    const tick = () => {
      if (cancelled) return
      if (!document.hidden) goNextRef.current()
      if (!cancelled) timer = window.setTimeout(tick, settings.autoRead.interval * 1000)
    }
    timer = window.setTimeout(tick, settings.autoRead.interval * 1000)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [autoReadActive, autoReadSuspended, settings.autoRead.interval])

  const toggleAutoRead = useCallback(() => {
    if (autoReadActive) {
      setAutoReadActive(false)
      setNotice(t('bookreader.auto_read.stopped'))
    } else {
      setAutoReadActive(true)
      setAutoReadSuspended(false)
      setNotice(t('bookreader.auto_read.started'))
    }
  }, [autoReadActive, t])

  const updateAutoRead = useCallback((patch: { interval?: number; autoNext?: boolean }) => {
    settings.update({ autoRead: { ...settings.autoRead, ...patch } })
  }, [settings])

  const updateReaderSettings = useCallback((patch: Partial<ReaderSettingsPatch>) => {
    settings.update(patch)
    if (patch.alwaysFullscreen === true && !getReaderFullscreenElement()) {
      void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
    } else if (patch.alwaysFullscreen === false && getReaderFullscreenElement()) {
      void exitReaderFullscreen().catch(() => undefined)
    }
  }, [settings, t])

  const changeDirection = useCallback((next: ReaderDirection) => {
    userChangedDirectionRef.current = true
    setDirectionOverride(null)
    settings.update({ readingDirection: next })
    if (next === 'WEBTOON' && pageApplied) requestScrollPage(page)
    setNotice(`${t('bookreader.changing_reading_direction')}: ${t(`enums.reading_direction.${next}`)}`)
  }, [settings, pageApplied, requestScrollPage, page, t])

  const cycleScale = useCallback(() => {
    if (effectiveWebtoon) {
      const index = (CONTINUOUS_SCALES.indexOf(settings.continuousScale) + 1) % CONTINUOUS_SCALES.length
      const next = CONTINUOUS_SCALES[index]
      settings.update({ continuousScale: next })
      setNotice(`${t('bookreader.cycling_scale')}: ${t(`bookreader.scale_type.continuous_${next}`)}`)
    } else {
      const index = (PAGED_SCALES.indexOf(settings.pagedScale) + 1) % PAGED_SCALES.length
      const next = PAGED_SCALES[index]
      settings.update({ pagedScale: next })
      setNotice(`${t('bookreader.cycling_scale')}: ${t(`bookreader.scale_type.${next.replaceAll('-', '_')}`)}`)
    }
  }, [effectiveWebtoon, settings, t])

  const cycleSidePadding = useCallback(() => {
    if (!effectiveWebtoon) return
    const index = (SIDE_PADDING_VALUES.indexOf(settings.sidePadding) + 1) % SIDE_PADDING_VALUES.length
    const next = SIDE_PADDING_VALUES[index]
    settings.update({ sidePadding: next })
    setNotice(`${t('bookreader.cycling_side_padding')}: ${next === 0 ? t('bookreader.settings.side_padding_none') : `${next}%`}`)
  }, [effectiveWebtoon, settings, t])

  const cyclePageMargin = useCallback(() => {
    if (!effectiveWebtoon) return
    const index = (PAGE_MARGIN_VALUES.indexOf(settings.pageMargin) + 1) % PAGE_MARGIN_VALUES.length
    const next = PAGE_MARGIN_VALUES[index]
    settings.update({ pageMargin: next })
    setNotice(`${t('bookreader.cycling_page_margin')}: ${next === 0 ? t('bookreader.settings.side_padding_none') : `${next}px`}`)
  }, [effectiveWebtoon, settings, t])

  const cyclePageLayout = useCallback(() => {
    if (effectiveWebtoon) return
    const layouts = ['single', 'double', 'double-no-cover'] as const
    const index = (layouts.indexOf(settings.pageLayout) + 1) % layouts.length
    const next = layouts[index]
    settings.update({ pageLayout: next })
    setNotice(`${t('bookreader.cycling_page_layout')}: ${t(`bookreader.paged_reader_layout.${next.replaceAll('-', '_')}`)}`)
  }, [effectiveWebtoon, settings, t])

  const toggleFullscreen = useCallback(() => {
    if (getReaderFullscreenElement()) void exitReaderFullscreen().catch(() => undefined)
    else void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
  }, [t])

  const closeDialog = useCallback(() => {
    if (menuOpen) {
      setMenuOpen(false)
      return
    }
    if (confirmDeleteBook) {
      setConfirmDeleteBook(false)
      return
    }
    if (showAutoReadSettings) {
      setShowAutoReadSettings(false)
      return
    }
    if (showExplorer) {
      setShowExplorer(false)
      return
    }
    if (showHelp) {
      setShowHelp(false)
      return
    }
    if (showSettings) {
      setShowSettings(false)
      return
    }
    if (showToolbars) {
      setShowToolbars(false)
      return
    }
    void closeReader()
  }, [menuOpen, confirmDeleteBook, showAutoReadSettings, showExplorer, showHelp, showSettings, showToolbars, closeReader])

  // Apply the server/local progress snapshot once pages and progress state are ready.
  useEffect(() => {
    if (pages.length === 0) return
    if (progress.status === 'loading' || progress.status === 'idle') return
    if (appliedSetupRef.current === progress.setupId) return
    appliedSetupRef.current = progress.setupId
    if (pageApplied) {
      // Subsequent setups for the same book (conflict/auth resync) must restore from
      // the freshly fetched server snapshot rather than the locally updated ?page=.
      if (progress.status !== 'ready') return
      const target = Math.min(Math.max(Math.round(progress.restorePage ?? 1), 1), pages.length)
      progress.primePage(target)
      setPage(pageIntent.restore(target, effectiveWebtoon))
      if (effectiveWebtoon) requestScrollPage(target)
      return
    }
    const params = new URLSearchParams(searchRef.current)
    const queryPage = Number(params.get('page'))
    const bookProgress = book.data?.readProgress && !book.data.readProgress.completed ? book.data.readProgress.page : undefined
    const candidate = Number.isFinite(queryPage) && queryPage >= 1 ? queryPage : (progress.restorePage ?? bookProgress ?? 1)
    const target = Math.min(Math.max(Math.round(candidate), 1), pages.length)
    progress.primePage(target)
    setPage(pageIntent.restore(target, effectiveWebtoon))
    setPageApplied(true)
    if (effectiveWebtoon) requestScrollPage(target)
  }, [pages.length, progress, book.data, effectiveWebtoon, requestScrollPage, pageApplied, pageIntent])

  useEffect(() => {
    userChangedDirectionRef.current = false
  }, [bookId])

  useEffect(() => {
    if (pageApplied) setAutoReadSuspended(false)
  }, [pageApplied])

  // Keep the URL shareable without treating restored positions as new intent.
  useEffect(() => {
    if (!pageApplied || pages.length === 0) return
    const params = new URLSearchParams(searchRef.current)
    params.set('page', String(page))
    const search = params.toString()
    if (search === searchRef.current.replace(/^\?/, '')) return
    navigate({ search }, { replace: true })
  }, [page, navigate, pageApplied, pages.length])

  useEffect(() => {
    if (directionOverride && directionOverride !== settings.readingDirection) {
      setNotice(`${t(`enums.reading_direction.${directionOverride}`)} (${t('bookreader.from_series_metadata')})`)
    }
  }, [directionOverride, settings.readingDirection, t])

  useEffect(() => {
    const meta = series.data?.metadata.readingDirection
    if (!meta || !DIRECTIONS.includes(meta as ReaderDirection)) return
    if (userChangedDirectionRef.current) return
    if (meta !== settings.readingDirection) setDirectionOverride(meta)
  }, [series.data?.id, series.data?.metadata.readingDirection, settings.readingDirection])

  useEffect(() => {
    if (!progress.issue) return
    setNotice(t(`reader.issue_${progress.issue}`))
  }, [progress.issue, t])

  useEffect(() => {
    const contextName = contextReadList ? readList.data?.name : undefined
    if (book.data) document.title = contextName ? `Komga - ${contextName} - ${title}` : `Komga - ${title}`
    return () => { document.title = 'Komga' }
  }, [book.data, title, contextReadList, readList.data?.name])

  useEffect(() => {
    const handler = () => setFullscreen(Boolean(getReaderFullscreenElement()))
    handler()
    document.addEventListener('fullscreenchange', handler)
    document.addEventListener('webkitfullscreenchange', handler)
    return () => {
      document.removeEventListener('fullscreenchange', handler)
      document.removeEventListener('webkitfullscreenchange', handler)
    }
  }, [])

  useEffect(() => {
    if (!settings.alwaysFullscreen || !fullscreenEnabled || getReaderFullscreenElement()) return
    void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
  }, [settings.alwaysFullscreen, fullscreenEnabled, t])

  useEffect(() => {
    return () => {
      if (getReaderFullscreenElement()) void exitReaderFullscreen().catch(() => undefined)
    }
  }, [])

  useEffect(() => {
    if (!jumpToNextBook) return
    const timer = window.setTimeout(() => setJumpToNextBook(false), JUMP_CONFIRMATION_MS)
    return () => window.clearTimeout(timer)
  }, [jumpToNextBook])

  useEffect(() => {
    if (!jumpToPreviousBook) return
    const timer = window.setTimeout(() => setJumpToPreviousBook(false), JUMP_CONFIRMATION_MS)
    return () => window.clearTimeout(timer)
  }, [jumpToPreviousBook])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return
      const target = event.target instanceof Element ? event.target : null

      if (event.key === 'Escape') {
        if (
          target?.closest(
            '[role="listbox"], [role="menu"], [role="dialog"], [data-slot="select-content"], [data-slot="dialog-content"], [data-slot="sheet-content"]',
          )
        ) {
          return
        }
        event.preventDefault()
        closeDialog()
        return
      }

      const dialogOpen = showSettings || showExplorer || showHelp || showAutoReadSettings || confirmDeleteBook || menuOpen
      if (dialogOpen) return
      if (
        target?.closest(
          'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="searchbox"], [role="slider"], [role="combobox"], [role="listbox"], [role="spinbutton"], [role="menu"]',
        )
      ) {
        return
      }
      if (
        isReaderNavigationKey(event.key) &&
        target?.closest(
          'button, a[href], summary, audio[controls], video[controls], [role="button"], [role="link"], [role="tab"], [role="checkbox"], [role="radio"], [role="switch"], [role^="menuitem"], [role="option"], [role="treeitem"], [role="gridcell"], [tabindex]:not([tabindex="-1"])',
        )
      ) return

      let handled = true
      if (event.key === 'Home') goToFirst()
      else if (event.key === 'End') goToLast()
      else if (event.key === 'PageDown' || event.key === ' ') goNext()
      else if (event.key === 'PageUp') goPrevious()
      else if (direction === 'VERTICAL' && event.key === 'ArrowDown') goNext()
      else if (direction === 'VERTICAL' && event.key === 'ArrowUp') goPrevious()
      else if (direction === 'WEBTOON' && event.key === 'ArrowDown') goNext()
      else if (direction === 'WEBTOON' && event.key === 'ArrowUp') goPrevious()
      else if (direction === 'LEFT_TO_RIGHT' && event.key === 'ArrowRight') goNext()
      else if (direction === 'LEFT_TO_RIGHT' && event.key === 'ArrowLeft') goPrevious()
      else if (direction === 'RIGHT_TO_LEFT' && event.key === 'ArrowLeft') goNext()
      else if (direction === 'RIGHT_TO_LEFT' && event.key === 'ArrowRight') goPrevious()
      else if (event.key.toLowerCase() === 'l') changeDirection('LEFT_TO_RIGHT')
      else if (event.key.toLowerCase() === 'r') changeDirection('RIGHT_TO_LEFT')
      else if (event.key.toLowerCase() === 'v') changeDirection('VERTICAL')
      else if (event.key.toLowerCase() === 'w') changeDirection('WEBTOON')
      else if (event.key.toLowerCase() === 'c') cycleScale()
      else if (event.key.toLowerCase() === 'f') toggleFullscreen()
      else if (event.key.toLowerCase() === 'a') toggleAutoRead()
      else if (event.key.toLowerCase() === 'd') cyclePageLayout()
      else if (event.key.toLowerCase() === 'p') cycleSidePadding()
      else if (event.key.toLowerCase() === 'n') cyclePageMargin()
      else if (event.key.toLowerCase() === 'm') setShowToolbars(value => !value)
      else if (event.key.toLowerCase() === 's') setShowSettings(value => !value)
      else if (event.key.toLowerCase() === 't') setShowExplorer(value => !value)
      else if (event.key.toLowerCase() === 'h') setShowHelp(value => !value)
      else handled = false

      if (handled) event.preventDefault()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [
    direction,
    showSettings,
    showExplorer,
    showHelp,
    showAutoReadSettings,
    confirmDeleteBook,
    menuOpen,
    closeDialog,
    goToFirst,
    goToLast,
    goNext,
    goPrevious,
    changeDirection,
    cycleScale,
    toggleFullscreen,
    toggleAutoRead,
    cyclePageLayout,
    cycleSidePadding,
    cyclePageMargin,
  ])

  const shortcutsHelp = useMemo<ReaderShortcutHelpCategory[]>(() => {
    const navigation: ReaderShortcutHelpItem[] = []
    if (direction === 'LEFT_TO_RIGHT') {
      navigation.push(
        shortcut('←', 'bookreader.shortcuts.previous_page'),
        shortcut('→', 'bookreader.shortcuts.next_page'),
      )
    } else if (direction === 'RIGHT_TO_LEFT') {
      navigation.push(
        shortcut('→', 'bookreader.shortcuts.previous_page'),
        shortcut('←', 'bookreader.shortcuts.next_page'),
      )
    } else if (direction === 'VERTICAL' || direction === 'WEBTOON') {
      navigation.push(
        shortcut('↑', 'bookreader.shortcuts.previous_page'),
        shortcut('↓', 'bookreader.shortcuts.next_page'),
      )
    }
    navigation.push(
      shortcut('Home', 'bookreader.shortcuts.first_page'),
      shortcut('End', 'bookreader.shortcuts.last_page'),
    )

    const settingsItems = [
      shortcut('L', 'bookreader.shortcuts.left_to_right'),
      shortcut('R', 'bookreader.shortcuts.right_to_left'),
      shortcut('V', 'bookreader.shortcuts.vertical'),
      shortcut('W', 'bookreader.shortcuts.webtoon'),
      shortcut('C', 'bookreader.shortcuts.cycle_scale'),
      shortcut('F', 'bookreader.shortcuts.fullscreen'),
      shortcut('A', 'bookreader.shortcuts.auto_read'),
    ]
    if (effectiveWebtoon) {
      settingsItems.push(
        shortcut('P', 'bookreader.shortcuts.cycle_side_padding'),
        shortcut('N', 'bookreader.shortcuts.cycle_page_margin'),
      )
    } else {
      settingsItems.push(shortcut('D', 'bookreader.shortcuts.cycle_page_layout'))
    }

    return [
      { title: t('bookreader.shortcuts.reader_navigation'), shortcuts: navigation },
      { title: t('bookreader.shortcuts.settings'), shortcuts: settingsItems },
      {
        title: t('bookreader.shortcuts.menus'),
        shortcuts: [
          shortcut('M', 'bookreader.shortcuts.show_hide_toolbars'),
          shortcut('S', 'bookreader.shortcuts.show_hide_settings'),
          shortcut('T', 'bookreader.shortcuts.show_hide_thumbnails'),
          shortcut('H', 'bookreader.shortcuts.show_hide_help'),
          shortcut('Escape', 'bookreader.shortcuts.close'),
        ],
      },
    ]
  }, [direction, effectiveWebtoon, t])

  const deleteCurrentBook = useCallback(async () => {
    if (deletingBook || !isAdmin || !book.data) return
    const source = { ...navigationContextRef.current }
    const sourceBook = book.data
    setDeletingBook(true)
    let deleted = false
    try {
      let next = siblings.next.data ?? undefined
      if (!next && !contextReadList && isRandomNextBookMode(settings.nextBookMode)) {
        const refreshed = await siblings.next.refetch()
        next = refreshed.data ?? undefined
      }
      if (!isCurrentReader(source)) return

      await progress.flush()
      if (!isCurrentReader(source)) return
      await deleteBookFile(sourceBook.id)
      deleted = true
      setConfirmDeleteBook(false)
      void queryClient.invalidateQueries({ queryKey: ['books'] })
      void queryClient.invalidateQueries({ queryKey: ['series'] })
      void queryClient.invalidateQueries({ queryKey: ['readlists'] })

      if (next?.id && next.id !== sourceBook.id) {
        await openSiblingBook(next)
      } else {
        navigate(`/libraries/${sourceBook.libraryId}`)
      }
    } catch (error) {
      if (deleted) {
        navigate(`/libraries/${sourceBook.libraryId}`)
      } else {
        setNotice(`${t('reader.delete_failed')}: ${errorMessage(error, t('common.error'))}`)
      }
    } finally {
      setDeletingBook(false)
    }
  }, [
    deletingBook,
    isAdmin,
    book.data,
    siblings.next,
    contextReadList,
    settings.nextBookMode,
    isCurrentReader,
    progress,
    queryClient,
    openSiblingBook,
    navigate,
    t,
  ])

  const downloadCurrentPage = useCallback(async () => {
    setMenuOpen(false)
    if (!book.data || !currentPage || mediaActionBusy) return
    setMediaActionBusy(true)
    try {
      const extension = currentPageDto?.fileName.split('.').pop() || 'jpg'
      await downloadUrlAsFile(
        withOriginalContentNegotiation(currentPage.url),
        `${book.data.name}-${currentPage.number}.${extension}`,
      )
    } catch (error) {
      setNotice(`${t('reader.download_failed')}: ${errorMessage(error, t('common.error'))}`)
    } finally {
      setMediaActionBusy(false)
    }
  }, [book.data, currentPage, currentPageDto, mediaActionBusy, t])

  const setCurrentPageAsPoster = useCallback(async (type: 'book' | 'series' | 'readlist') => {
    setMenuOpen(false)
    if (!book.data || !currentPage || mediaActionBusy) return
    if (type === 'readlist' && !context?.id) return
    setMediaActionBusy(true)
    try {
      const imageFile = await fetchFileFromUrl(withOriginalContentNegotiation(currentPage.url), 'poster', 'image/jpeg')
      const resized = await resizeImageFile(imageFile)
      if (type === 'book') await uploadBookThumbnail(book.data.id, resized, true)
      else if (type === 'series') await uploadSeriesThumbnail(book.data.seriesId, resized, true)
      else await uploadReadListThumbnail(context?.id as string, resized, true)

      void queryClient.invalidateQueries({ queryKey: ['books'] })
      void queryClient.invalidateQueries({ queryKey: ['series'] })
      void queryClient.invalidateQueries({ queryKey: ['readlists'] })
      setNotice(t(`bookreader.notification_poster_set_${type}`))
    } catch (error) {
      setNotice(`${t('reader.poster_failed')}: ${errorMessage(error, t('common.error'))}`)
    } finally {
      setMediaActionBusy(false)
    }
  }, [book.data, currentPage, mediaActionBusy, context?.id, queryClient, t])

  if (book.isLoading || pagesQuery.isLoading) {
    return (
      <div className="fixed inset-0 grid place-items-center" style={{ backgroundColor: background }}>
        <Spinner className="size-8" style={{ color: foreground }} />
      </div>
    )
  }

  if (book.isError || pagesQuery.isError || !book.data) {
    return (
      <div className="fixed inset-0 grid place-items-center bg-background p-6">
        <div className="flex flex-col items-center gap-4">
          <EmptyState title={t('reader.load_failed')} subtitle={t('reader.load_failed_hint')} />
          <Button variant="outline" onClick={() => navigate('/')}>
            <ArrowLeft className="size-4" />
            {t('common.back_home')}
          </Button>
        </div>
      </div>
    )
  }

  if (pages.length === 0) {
    return (
      <div className="fixed inset-0 grid place-items-center bg-background p-6">
        <div className="flex flex-col items-center gap-4">
          <EmptyState title={t('reader.empty_title')} subtitle={t('reader.empty_hint')} />
          <Button variant="outline" onClick={() => void closeReader()}>
            <ArrowLeft className="size-4" />
            {t('reader.back_to_book')}
          </Button>
        </div>
      </div>
    )
  }

  if (!pageApplied) {
    return (
      <div className="fixed inset-0 grid place-items-center" style={{ backgroundColor: background }}>
        <Spinner className="size-8" style={{ color: foreground }} />
      </div>
    )
  }

  return (
    <div
      className="fixed inset-0 z-30 overflow-hidden"
      style={{ backgroundColor: background, color: foreground }}
      onTouchStart={(event) => {
        if (!settings.swipe || effectiveWebtoon) return
        touchRef.current = { x: event.touches[0].clientX, y: event.touches[0].clientY }
      }}
      onTouchEnd={(event) => {
        if (!settings.swipe || effectiveWebtoon || !touchRef.current) return
        const dx = event.changedTouches[0].clientX - touchRef.current.x
        const dy = event.changedTouches[0].clientY - touchRef.current.y
        touchRef.current = null
        if (direction !== 'VERTICAL' && Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) {
          if ((dx < 0) !== (direction === 'RIGHT_TO_LEFT')) goNext()
          else goPrevious()
        } else if (direction === 'VERTICAL' && Math.abs(dy) > 50 && Math.abs(dy) >= Math.abs(dx)) {
          if (dy < 0) goNext()
          else goPrevious()
        }
      }}
    >
      {effectiveWebtoon ? (
        <ContinuousView
          pages={pages}
          page={page}
          scale={settings.continuousScale}
          sidePadding={settings.sidePadding}
          pageMargin={settings.pageMargin}
          animations={settings.animations && !autoReadActive}
          scrollRequest={scrollRequest}
          onPageChange={handleContinuousPageChange}
          onUserScroll={handleContinuousUserScroll}
          onMenu={() => setShowToolbars((value) => !value)}
          onPreviousBoundary={jumpToPrevious}
          onNextBoundary={jumpToNext}
        />
      ) : (
        <PagedView
          spreads={spreads}
          page={page}
          direction={direction as 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT' | 'VERTICAL'}
          scale={settings.pagedScale}
          animations={settings.animations && !autoReadActive}
          onPrevious={goPrevious}
          onNext={goNext}
          onMenu={() => setShowToolbars((value) => !value)}
        />
      )}

      {showToolbars && (
        <>
          <header className="absolute inset-x-0 top-0 z-20 flex min-h-12 items-center gap-1 overflow-x-auto bg-sidebar/90 px-2 pt-[env(safe-area-inset-top)] text-sidebar-foreground backdrop-blur-xs">
            <Button variant="ghost" size="icon-sm" onClick={() => void closeReader()} aria-label={t('reader.back_to_book')}>
              <ArrowLeft className="size-4" />
            </Button>
            <ReaderMarqueeTitle title={title} />
            {isAdmin && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    disabled={deletingBook}
                    onClick={() => setConfirmDeleteBook(true)}
                    aria-label={t('menu.delete')}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>{t('menu.delete')}</TooltipContent>
              </Tooltip>
            )}
            <div className="min-w-2 flex-1" />
            {incognito && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="inline-flex size-8 items-center justify-center" aria-label={t('reader.incognito')}>
                    <EyeOff className="size-4" />
                  </span>
                </TooltipTrigger>
                <TooltipContent>{t('bookreader.tooltip_incognito')}</TooltipContent>
              </Tooltip>
            )}
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={toggleAutoRead}
                  aria-label={t('bookreader.auto_read.toggle')}
                  className={autoReadActive ? 'text-primary' : undefined}
                >
                  {autoReadActive ? <Pause className="size-4" /> : <Play className="size-4" />}
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('bookreader.auto_read.toggle')}</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger asChild>
                <span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={toggleFullscreen}
                    disabled={!fullscreenEnabled}
                    aria-label={t('reader.fullscreen')}
                  >
                    {fullscreen ? <Minimize className="size-4" /> : <Maximize className="size-4" />}
                  </Button>
                </span>
              </TooltipTrigger>
              <TooltipContent>{t('reader.fullscreen')}</TooltipContent>
            </Tooltip>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-sm" onClick={() => setShowSettings(true)} aria-label={t('reader.settings')}>
                  <Settings className="size-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>{t('reader.settings')}</TooltipContent>
            </Tooltip>
            <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
              <Tooltip>
                <TooltipTrigger asChild>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label={t('common.more')}>
                      <MoreVertical className="size-4" />
                    </Button>
                  </DropdownMenuTrigger>
                </TooltipTrigger>
                <TooltipContent>{t('common.more')}</TooltipContent>
              </Tooltip>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => setShowExplorer(true)}>
                  <LayoutGrid className="size-4" />
                  {t('reader.thumbnails')}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => setShowAutoReadSettings(true)}>
                  <Timer className="size-4" />
                  {t('bookreader.auto_read.settings')}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => setShowHelp(true)}>
                  <HelpCircle className="size-4" />
                  {t('reader.shortcut_help')}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem disabled={mediaActionBusy} onSelect={() => void downloadCurrentPage()}>
                  <Download className="size-4" />
                  {t('bookreader.download_current_page')}
                </DropdownMenuItem>
                <DropdownMenuItem disabled={mediaActionBusy} onSelect={() => void setCurrentPageAsPoster('book')}>
                  <Image className="size-4" />
                  {t('bookreader.set_current_page_as_book_poster')}
                </DropdownMenuItem>
                {!book.data.oneshot && (
                  <DropdownMenuItem disabled={mediaActionBusy} onSelect={() => void setCurrentPageAsPoster('series')}>
                    <Image className="size-4" />
                    {t('bookreader.set_current_page_as_series_poster')}
                  </DropdownMenuItem>
                )}
                {contextReadList && (
                  <DropdownMenuItem disabled={mediaActionBusy} onSelect={() => void setCurrentPageAsPoster('readlist')}>
                    <Image className="size-4" />
                    {t('bookreader.set_current_page_as_readlist_poster')}
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </header>

          <ReaderNavBar
            page={page}
            pageCount={pages.length}
            siblingPrevious={Boolean(siblingPrevious)}
            onPreviousBook={previousBook}
            onNextBook={nextBook}
            onGoToPage={goToPage}
            onGoFirst={goToFirst}
            onGoLast={goToLast}
            onGoPrevious={goPrevious}
            onGoNext={goNext}
          />
        </>
      )}

      <ReaderSettingsDrawer
        open={showSettings}
        value={{
          direction,
          pageLayout: settings.pageLayout,
          backgroundColor: settings.backgroundColor,
          pagedScale: settings.pagedScale,
          continuousScale: settings.continuousScale,
          sidePadding: settings.sidePadding,
          pageMargin: settings.pageMargin,
          swipe: settings.swipe,
          animations: settings.animations,
          alwaysFullscreen: settings.alwaysFullscreen,
          nextBookMode: settings.nextBookMode,
        }}
        showNextBookMode={!contextReadList}
        fullscreenEnabled={fullscreenEnabled}
        onClose={() => setShowSettings(false)}
        onDirectionChange={changeDirection}
        onChange={updateReaderSettings}
      />

      <AutoReadSettingsDialog
        open={showAutoReadSettings}
        interval={settings.autoRead.interval}
        autoNext={settings.autoRead.autoNext}
        onClose={() => setShowAutoReadSettings(false)}
        onChange={updateAutoRead}
      />

      <ShortcutHelpDialog open={showHelp} categories={shortcutsHelp} onClose={() => setShowHelp(false)} />

      <ThumbnailExplorerDialog
        open={showExplorer}
        bookId={bookId}
        pagesCount={pages.length}
        initialPage={page}
        onClose={() => setShowExplorer(false)}
        onSelectPage={(target) => {
          setShowExplorer(false)
          goToPage(target)
        }}
      />

      {jumpToPreviousBook && (
        <div
          role="status"
          className="fixed left-1/2 top-4 z-50 -translate-x-1/2 rounded-2xl bg-info px-4 py-2.5 text-center text-sm font-medium text-info-foreground shadow-lg"
        >
          <div>{t('bookreader.beginning_of_book')}</div>
          {siblingPrevious && <div>{t('bookreader.move_previous')}</div>}
        </div>
      )}

      {jumpToNextBook && (
        <div
          role="status"
          className="fixed left-1/2 top-4 z-50 -translate-x-1/2 rounded-2xl bg-info px-4 py-2.5 text-center text-sm font-medium text-info-foreground shadow-lg"
        >
          <div>{t('bookreader.end_of_book')}</div>
          <div>{siblingNext ? t('bookreader.move_next') : t('bookreader.move_next_exit')}</div>
        </div>
      )}

      <ConfirmationDialog
        open={confirmDeleteBook}
        title={t('dialog.delete_book.dialog_title')}
        description={
          <span
            dangerouslySetInnerHTML={{
              __html: t('dialog.delete_book.warning_html', { name: escapeHtml(book.data.metadata.title) }),
            }}
          />
        }
        confirmLabel={t('dialog.delete_book.button_confirm')}
        destructive
        busy={deletingBook}
        onClose={() => setConfirmDeleteBook(false)}
        onConfirm={() => void deleteCurrentBook()}
      />
    </div>
  )
}
