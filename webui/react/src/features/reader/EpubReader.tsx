import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import D2Reader, { type Locator } from '@d-i-t-a/reader'
import { useQuery } from '@tanstack/react-query'
import {
  ArrowLeft,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  HelpCircle,
  ListTree,
  Maximize,
  Minimize,
  Redo2,
  Settings,
  Undo2,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import './epubReader.css'

import { useMe } from '@/api/authHooks'
import { getBook } from '@/api/books'
import { useBook } from '@/api/bookHooks'
import { useReadList } from '@/api/collectionHooks'
import { getFontFamilies } from '@/api/fonts'
import { queryKeys } from '@/api/queryKeys'
import { useSeries } from '@/api/seriesHooks'
import type { BookDto } from '@/api/types'
import { useResolvedTheme } from '@/app/systemSync'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { readRouteForBookMedia } from '@/lib/bookFormat'
import { isRandomNextBookMode, READER_NEXT_BOOK_MODES, type ReaderNextBookMode } from '@/lib/readerNextBook'
import { locatorToR2Locator, toReaderNavigationTarget } from '@/lib/readium'
import { bookManifestUrl, bookPositionsUrl, fontResourceCssUrl } from '@/lib/urls'
import { useEpubReaderStore, type EpubAppearance } from '@/stores/epubReaderStore'
import { useReaderStore } from '@/stores/readerStore'

import { EpubSettingsDrawer } from './EpubSettingsDrawer'
import { flattenToc, type EpubTocEntry } from './epubToc'
import {
  exitReaderFullscreen,
  getReaderFullscreenElement,
  readerFullscreenEnabled,
  requestReaderFullscreen,
} from './readerFullscreen'
import { ShortcutHelpDialog, type ReaderShortcutHelpCategory, type ReaderShortcutHelpItem } from './ShortcutHelpDialog'
import { TocList } from './TocList'
import { useEpubProgress } from './useEpubProgress'
import { useReaderSiblings } from './useReaderSiblings'

import readiumCssBeforeUrl from '@/assets/readium/ReadiumCSS-before.css.resource?url'
import readiumCssDefaultUrl from '@/assets/readium/ReadiumCSS-default.css.resource?url'
import readiumCssAfterUrl from '@/assets/readium/ReadiumCSS-after.css.resource?url'
import r2d2bcPopupCssUrl from '@/assets/readium/r2d2bc/popup.css.resource?url'
import r2d2bcPopoverCssUrl from '@/assets/readium/r2d2bc/popover.css.resource?url'
import r2d2bcStyleCssUrl from '@/assets/readium/r2d2bc/style.css.resource?url'

type ReaderContext = { origin: 'READLIST'; id: string } | undefined

/** Minimal engine surface used by this reader; the fork's runtime accepts string
 *  values (appearance, columnCount, direction, fontFamily) its upstream types narrow incorrectly. */
interface EpubEngine {
  // The vendor reader's camel-case export can turn missing optional lists into `{}`;
  // keep these as unknown and normalize at the engine boundary instead of trusting
  // the upstream type declarations.
  tableOfContents?: unknown
  landmarks?: unknown
  pageList?: unknown
  publicationLayout?: string
  history?: Locator[]
  historyCurrentIndex?: number
  applyUserSettings: (settings: Record<string, unknown>) => Promise<void> | void
  goTo: (locator: { href: string; locations?: { progression?: number; fragment?: string } }) => Promise<void> | void
  historyBack: () => void
  historyForward: () => void
  nextPage: () => void
  previousPage: () => void
  nextResource?: () => void
  previousResource?: () => void
  stop: () => void
}

function engineTocEntries(value: unknown): EpubTocEntry[] | undefined {
  return Array.isArray(value) ? (value as EpubTocEntry[]) : undefined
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

function appearanceSuffix(appearance: EpubAppearance): string {
  return appearance.replace('readium-', '').replace('-on', '').replace('default', 'day')
}

function setNotice(message: string | null) {
  if (message) toast(message)
}

export function EpubReader() {
  const { bookId = '' } = useParams()
  // Remount per book so engine teardown and progress flushing stay simple and complete.
  return <EpubReaderInner key={bookId} bookId={bookId} />
}

function EpubReaderInner({ bookId }: { bookId: string }) {
  const { t } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const { data: user } = useMe()
  const book = useBook(bookId)
  const series = useSeries(book.data?.seriesId)
  const epubSettings = useEpubReaderStore()
  const readerSettings = useReaderStore()
  const resolvedMode = useResolvedTheme()

  const context = useMemo(() => readContext(location.search), [location.search])
  const contextReadList = Boolean(context)
  const readList = useReadList(context?.id)
  const incognito = useMemo(
    () => new URLSearchParams(location.search).get('incognito') === 'true',
    [location.search],
  )

  const progress = useEpubProgress(bookId, user?.id, incognito)
  const siblings = useReaderSiblings({
    book: book.data,
    readListId: context?.id,
    nextBookMode: readerSettings.nextBookMode,
  })
  const fonts = useQuery({
    queryKey: queryKeys.fonts.families,
    queryFn: getFontFamilies,
    staleTime: 5 * 60 * 1000,
  })

  const [engineReady, setEngineReady] = useState(false)
  const [engineError, setEngineError] = useState(false)
  const [tocs, setTocs] = useState<{ toc?: EpubTocEntry[]; landmarks?: EpubTocEntry[]; pageList?: EpubTocEntry[] }>({})
  const [currentLocation, setCurrentLocation] = useState<Locator | undefined>(undefined)
  const [historyCanGoBack, setHistoryCanGoBack] = useState(false)
  const [historyCanGoForward, setHistoryCanGoForward] = useState(false)
  const [progressionTitle, setProgressionTitle] = useState<string | undefined>(undefined)
  const [progressionPage, setProgressionPage] = useState<number | undefined>(undefined)
  const [progressionPageCount, setProgressionPageCount] = useState<number | undefined>(undefined)
  const [effectiveDirection, setEffectiveDirection] = useState('ltr')
  const [fixedLayout, setFixedLayout] = useState(false)
  const [showToolbars, setShowToolbars] = useState(false)
  const [showSettings, setShowSettings] = useState(false)
  const [showToc, setShowToc] = useState(false)
  const [tocTab, setTocTab] = useState(0)
  const [showHelp, setShowHelp] = useState(false)
  const [fullscreen, setFullscreen] = useState(false)

  const engineRef = useRef<EpubEngine | null>(null)
  const engineGenerationRef = useRef(0)
  const engineSetupCompleteRef = useRef(false)
  const captureEnabledRef = useRef(false)
  const initialLocationPendingRef = useRef(true)
  const lastLocationSnapshotRef = useRef('')
  const clickTimerRef = useRef<number | null>(null)
  const fullscreenEnabled = typeof document !== 'undefined' && readerFullscreenEnabled()
  const activeRef = useRef(false)
  const navigationContextRef = useRef({
    bookId,
    mode: readerSettings.nextBookMode,
    path: location.pathname,
    search: location.search,
  })

  useEffect(() => {
    activeRef.current = true
    return () => {
      activeRef.current = false
    }
  }, [])

  useEffect(() => {
    navigationContextRef.current = {
      bookId,
      mode: readerSettings.nextBookMode,
      path: location.pathname,
      search: location.search,
    }
  }, [bookId, readerSettings.nextBookMode, location.pathname, location.search])

  // Refs mirroring the latest render values for use inside engine callbacks, which
  // close over the loading generation and must not capture stale state.
  const progressRef = useRef(progress)
  progressRef.current = progress
  const epubSettingsRef = useRef(epubSettings)
  epubSettingsRef.current = epubSettings
  const verticalScrollRef = useRef(epubSettings.verticalScroll)
  verticalScrollRef.current = epubSettings.verticalScroll
  const navigationClickRef = useRef(epubSettings.navigationClick)
  navigationClickRef.current = epubSettings.navigationClick
  const effectiveDirectionRef = useRef(effectiveDirection)
  effectiveDirectionRef.current = effectiveDirection

  const title = book.data ? bookTitleCompact(book.data, series.data?.metadata.title) : ''
  const isRtl = effectiveDirection === 'rtl'

  const fontFamilyOptions = useMemo(() => {
    const additional = (fonts.data ?? []).map(family => ({ text: family.name, value: family.family }))
    return [{ text: t('epubreader.publisher_font'), value: 'Original' }, ...additional]
  }, [fonts.data, t])

  const closeReader = useCallback(async () => {
    await progressRef.current.flush()
    const query = readerQuery(context, false)
    if (book.data) {
      navigate((book.data.oneshot
        ? `/oneshots/${book.data.seriesId}`
        : `/books/${book.data.id}`) + query)
    } else {
      navigate('/')
    }
  }, [book.data, navigate, context])

  const closeReaderRef = useRef(closeReader)
  closeReaderRef.current = closeReader

  // Engine lifecycle: (re)load once the book payload, font families and the prepared
  // progress session are available. `progress.setupId` increments on every fresh
  // prepare (initial load, conflict restore, authentication recovery) and reloads
  // the engine with the newly restored position, mirroring the legacy reader.
  useEffect(() => {
    if (!book.data) return
    if (progress.status === 'idle' || progress.status === 'loading') return
    if (!fonts.isSuccess && !fonts.isError) return

    const generation = ++engineGenerationRef.current
    engineSetupCompleteRef.current = false
    captureEnabledRef.current = false
    initialLocationPendingRef.current = true
    lastLocationSnapshotRef.current = ''
    setEngineReady(false)
    setEngineError(false)
    setTocs({})
    setCurrentLocation(undefined)
    setHistoryCanGoBack(false)
    setHistoryCanGoForward(false)

    const settings = epubSettingsRef.current
    const fontInjectables = (fonts.data ?? []).map(family => ({
      type: 'style' as const,
      url: fontResourceCssUrl(family.family),
      fontFamily: family.family,
    }))

    let cancelled = false
    let engine: EpubEngine | null = null

    void (async () => {
      try {
        const loaded = await D2Reader.load({
          url: new URL(bookManifestUrl(bookId)),
          userSettings: {
            appearance: settings.appearance,
            pageMargins: settings.pageMargins,
            lineHeight: settings.lineHeight,
            fontSize: settings.fontSize,
            verticalScroll: settings.verticalScroll,
            columnCount: settings.columnCount,
            direction: settings.direction,
            fontFamily: settings.fontFamily,
            fixedLayoutMargin: 0,
            fixedLayoutShadow: false,
          },
          storageType: 'memory',
          lastReadingPosition: progressRef.current.restorePosition,
          injectables: [
            { type: 'style', url: readiumCssBeforeUrl, r2before: true },
            { type: 'style', url: readiumCssDefaultUrl, r2default: true },
            { type: 'style', url: readiumCssAfterUrl, r2after: true },
            { type: 'style', url: r2d2bcPopupCssUrl },
            { type: 'style', url: r2d2bcPopoverCssUrl },
            { type: 'style', url: r2d2bcStyleCssUrl },
            ...fontInjectables,
          ],
          requestConfig: {
            credentials: 'include',
          },
          attributes: {
            margin: 0,
            navHeight: 10,
            iframePaddingTop: 20,
            bottomInfoHeight: 35,
          },
          rights: {
            enableBookmarks: false,
            enableAnnotations: false,
            enableTTS: false,
            enableSearch: false,
            enableTimeline: false,
            enableDefinitions: false,
            enableContentProtection: false,
            enableMediaOverlays: false,
            enablePageBreaks: false,
            autoGeneratePositions: false,
            enableLineFocus: false,
            customKeyboardEvents: false,
            enableHistory: true,
            enableCitations: false,
            enableConsumption: false,
          },
          services: {
            positions: new URL(bookPositionsUrl(bookId)),
          },
          api: {
            updateCurrentLocation: (location2: Locator) => {
              if (generation !== engineGenerationRef.current) return Promise.resolve(location2)

              const active = engineRef.current
              setHistoryCanGoBack((active?.historyCurrentIndex ?? 0) > 0)
              setHistoryCanGoForward(
                (active?.historyCurrentIndex ?? 0) < (active?.history?.length ?? 0) - 1,
              )

              const snapshot = JSON.stringify(locatorToR2Locator(location2))
              if (initialLocationPendingRef.current) {
                // The first generation-bound locator callback is the restoration
                // baseline: it is never captured. Capture starts only once engine
                // setup has completed as well, mirroring the legacy readiness gate.
                initialLocationPendingRef.current = false
                captureEnabledRef.current = engineSetupCompleteRef.current
              } else if (snapshot !== lastLocationSnapshotRef.current) {
                if (captureEnabledRef.current) progressRef.current.captureLocation(location2)
              }
              lastLocationSnapshotRef.current = snapshot
              setCurrentLocation(location2)
              return Promise.resolve(location2)
            },
            keydownFallthrough: (event: KeyboardEvent) => keydownHandlerRef.current(event),
            clickThrough: (event: MouseEvent) => clickThroughRef.current(event),
            positionInfo: (location2: Locator) => {
              if (generation !== engineGenerationRef.current) return
              setProgressionPage(location2.displayInfo?.resourceScreenIndex)
              setProgressionPageCount(location2.displayInfo?.resourceScreenCount)
            },
            chapterInfo: (chapterTitle?: string) => {
              if (generation !== engineGenerationRef.current) return
              setProgressionTitle(chapterTitle)
            },
            direction: (dir: string) => {
              if (generation !== engineGenerationRef.current) return
              setEffectiveDirection(dir)
            },
          },
        } as Parameters<typeof D2Reader.load>[0])

        if (cancelled || generation !== engineGenerationRef.current) {
          ;(loaded as unknown as EpubEngine).stop?.()
          return
        }
        engine = loaded as unknown as EpubEngine
        engineRef.current = engine
        engineSetupCompleteRef.current = true
        if (!initialLocationPendingRef.current) captureEnabledRef.current = true

        setFixedLayout(engine.publicationLayout === 'fixed')
        setTocs({
          toc: engineTocEntries(engine.tableOfContents),
          landmarks: engineTocEntries(engine.landmarks),
          pageList: engineTocEntries(engine.pageList),
        })
        setEngineReady(true)

        // Force the initial appearance sync with the global app theme, mirroring the
        // legacy reader: sepia survives in-session switches, but every fresh engine
        // setup starts aligned with the global light/dark mode.
        const globalAppearance: EpubAppearance = resolvedMode === 'dark' ? 'readium-night-on' : 'readium-default-on'
        if (epubSettingsRef.current.appearance !== globalAppearance) {
          epubSettingsRef.current.update({ appearance: globalAppearance })
        }
      } catch {
        if (!cancelled && generation === engineGenerationRef.current) setEngineError(true)
      }
    })()

    return () => {
      cancelled = true
      captureEnabledRef.current = false
      engineRef.current = null
      try {
        ;(engine as EpubEngine | null)?.stop?.()
      } catch {
        // Engine teardown is best-effort; a half-initialized engine can throw.
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bookId, book.data?.id, progress.setupId, progress.status, fonts.isSuccess, fonts.isError])

  // Follow the global theme during the session unless the user picked sepia.
  useEffect(() => {
    if (!engineReady) return
    const globalAppearance: EpubAppearance = resolvedMode === 'dark' ? 'readium-night-on' : 'readium-default-on'
    if (epubSettings.appearance !== 'readium-sepia-on' && epubSettings.appearance !== globalAppearance) {
      epubSettings.update({ appearance: globalAppearance })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resolvedMode, engineReady])

  // Live-apply display settings to the running engine.
  useEffect(() => {
    const engine = engineRef.current
    if (!engine || !engineReady) return
    void engine.applyUserSettings({
      appearance: epubSettings.appearance,
      verticalScroll: epubSettings.verticalScroll,
      columnCount: epubSettings.columnCount,
      direction: epubSettings.direction,
      fontSize: epubSettings.fontSize,
      lineHeight: epubSettings.lineHeight,
      pageMargins: epubSettings.pageMargins,
      fontFamily: epubSettings.fontFamily,
    })
  }, [
    engineReady,
    epubSettings.appearance,
    epubSettings.verticalScroll,
    epubSettings.columnCount,
    epubSettings.direction,
    epubSettings.fontSize,
    epubSettings.lineHeight,
    epubSettings.pageMargins,
    epubSettings.fontFamily,
  ])

  const goToPreviousChapter = useCallback(() => {
    const engine = engineRef.current
    if (!engine) return
    if (typeof engine.previousResource === 'function') engine.previousResource()
    else engine.previousPage()
  }, [])

  const goToNextChapter = useCallback(() => {
    const engine = engineRef.current
    if (!engine) return
    if (typeof engine.nextResource === 'function') engine.nextResource()
    else engine.nextPage()
  }, [])

  const navigateToHref = useCallback((rawHref: string): boolean => {
    const href = rawHref?.trim()
    if (!href || href.startsWith('#') || href.startsWith('mailto:') || href.startsWith('tel:') || /^javascript:/i.test(href)) {
      return false
    }
    if (/^(https?:)?\/\//i.test(href) && !href.includes('/api/v1/books/')) {
      return false
    }

    const target = toReaderNavigationTarget(href, bookId, currentLocation?.href)
    if (!target.href) return false

    engineRef.current?.goTo({
      href: target.href,
      locations: target.fragment ? { fragment: target.fragment } : { progression: 0 },
    })
    return true
  }, [bookId, currentLocation?.href])

  const goToEntry = useCallback((entry: EpubTocEntry) => {
    if (entry.href !== undefined && navigateToHref(entry.href)) {
      setShowToc(false)
    }
  }, [navigateToHref])

  const openSiblingBook = useCallback(async (target: BookDto) => {
    const source = { ...navigationContextRef.current }
    await progressRef.current.flush()
    const fullTarget = target.media?.mediaProfile ? target : await getBook(target.id)
    const current = navigationContextRef.current
    if (!activeRef.current
      || current.bookId !== source.bookId
      || current.mode !== source.mode
      || current.path !== source.path
      || current.search !== source.search) return
    navigate(readRouteForBookMedia(fullTarget.id, fullTarget.media) + readerQuery(context, incognito))
  }, [navigate, context, incognito])

  const nextBook = useCallback(async () => {
    let target = siblings.next.data ?? undefined
    if (!target && (siblings.next.data === undefined || (!contextReadList && isRandomNextBookMode(readerSettings.nextBookMode)))) {
      const refreshed = await siblings.next.refetch()
      target = refreshed.data ?? undefined
    }

    if (!target) {
      await closeReader()
      return
    }
    await openSiblingBook(target)
  }, [siblings.next, contextReadList, readerSettings.nextBookMode, closeReader, openSiblingBook])

  const previousBook = useCallback(async () => {
    const target = siblings.previous.data ?? undefined
    if (!target) return
    await openSiblingBook(target)
  }, [siblings.previous.data, openSiblingBook])

  const toggleFullscreen = useCallback(() => {
    if (getReaderFullscreenElement()) void exitReaderFullscreen().catch(() => undefined)
    else void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
  }, [t])

  const closeDialog = useCallback(() => {
    if (showToc) {
      setShowToc(false)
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
    void closeReaderRef.current()
  }, [showToc, showHelp, showSettings, showToolbars])

  const cycleViewingTheme = useCallback(() => {
    const order: EpubAppearance[] = ['readium-default-on', 'readium-sepia-on', 'readium-night-on']
    const index = (order.indexOf(epubSettings.appearance) + 1) % order.length
    const next = order[index]
    epubSettings.update({ appearance: next })
    const labelKey = next === 'readium-default-on' ? 'day' : next === 'readium-sepia-on' ? 'sepia' : 'night'
    setNotice(`${t('epubreader.settings.viewing_theme')}: ${t(`enums.epubreader.appearances.${labelKey}`)}`)
  }, [epubSettings, t])

  const changeLayout = useCallback((scroll: boolean) => {
    epubSettings.update({ verticalScroll: scroll })
    setNotice(`${t('epubreader.settings.layout')}: ${t(scroll ? 'epubreader.settings.layout_scroll' : 'epubreader.settings.layout_paginated')}`)
  }, [epubSettings, t])

  const cyclePagination = useCallback(() => {
    if (epubSettings.verticalScroll) {
      epubSettings.update({ columnCount: 'auto', verticalScroll: false })
      setNotice(`${t('epubreader.settings.layout')}: ${t('epubreader.settings.layout_paginated')}`)
    } else {
      const counts = ['auto', '1', '2'] as const
      const index = (counts.indexOf(epubSettings.columnCount) + 1) % counts.length
      const next = counts[index]
      epubSettings.update({ columnCount: next })
      const labelKey = next === 'auto' ? 'auto' : next === '1' ? 'one' : 'two'
      setNotice(`${t('epubreader.settings.column_count')}: ${t(`enums.epubreader.column_count.${labelKey}`)}`)
    }
  }, [epubSettings, t])

  const changeFontSize = useCallback((increase: boolean) => {
    epubSettings.update({ fontSize: epubSettings.fontSize + (increase ? 10 : -10) })
  }, [epubSettings])

  // Prevent DITA's document-level keydown handler from hijacking navigation keys
  // (e.g. Arrow/Space/Escape) when an overlay is open or an interactive control
  // such as a Radix Slider or Select owns focus. Preserve native activation of
  // host buttons without intercepting the engine's shortcuts in the iframe.
  useEffect(() => {
    const dialogOpen = showSettings || showToc || showHelp
    const onBodyKeyDown = (event: KeyboardEvent) => {
      const target = event.target instanceof HTMLElement ? event.target : null
      const nativeControl = target?.closest(
        'button, a[href], summary, [role="button"], [role="link"], [role="checkbox"], [role="radio"], [role="switch"], [role="tab"], [role="menuitem"]',
      )
      const controlNavigationKey = !event.ctrlKey && !event.metaKey && !event.altKey && (
        event.code === 'Space' || event.key === 'ArrowLeft' || event.key === 'ArrowRight'
      )
      if (
        event.defaultPrevented ||
        dialogOpen ||
        (nativeControl && controlNavigationKey) ||
        target?.closest(
          'input, textarea, select, [contenteditable="true"], [role="slider"], [role="combobox"], [role="listbox"], [role="spinbutton"], [role="menu"], [role="dialog"], [data-slot="select-content"], [data-slot="dialog-content"], [data-slot="sheet-content"]',
        )
      ) {
        event.stopPropagation()
      }
    }
    document.body.addEventListener('keydown', onBodyKeyDown)
    return () => document.body.removeEventListener('keydown', onBodyKeyDown)
  }, [showSettings, showToc, showHelp])

  // Keyboard shortcuts arrive through the engine's keydown fallthrough, both for
  // host-document and iframe-originated events; arrow/space navigation itself is
  // handled inside the engine. The engine already filters input elements and
  // non-collapsed selections before forwarding.
  const keydownHandlerRef = useRef<(event: KeyboardEvent) => void>(() => undefined)
  keydownHandlerRef.current = (event: KeyboardEvent) => {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return
    const target = event.target instanceof HTMLElement ? event.target : null
    if (
      target?.closest(
        'input, textarea, select, [contenteditable="true"], [role="slider"], [role="combobox"], [role="listbox"], [role="spinbutton"], [role="menu"], [role="dialog"], [data-slot="select-content"], [data-slot="dialog-content"], [data-slot="sheet-content"]',
      )
    ) {
      return
    }
    const key = event.key

    if (key === 'Escape') {
      closeDialog()
      return
    }
    const dialogOpen = showSettings || showToc || showHelp
    if (dialogOpen) return

    switch (key.toLowerCase()) {
      case 'v':
        if (!fixedLayout) changeLayout(true)
        break
      case 'p':
        cyclePagination()
        break
      case 'a':
        cycleViewingTheme()
        break
      case '+':
        changeFontSize(true)
        break
      case '-':
        changeFontSize(false)
        break
      case 'f':
        toggleFullscreen()
        break
      case 'm':
        setShowToolbars(value => !value)
        break
      case 's':
        setShowSettings(value => !value)
        break
      case 't':
        setShowToc(value => !value)
        break
      case 'h':
        setShowHelp(value => !value)
        break
    }
  }

  // Click-through handling: internal anchor navigation first, then zoned page turns,
  // then toolbar toggling. Mirrors the legacy single/double click discrimination and
  // the iframe coordinate scaling.
  const clickThroughRef = useRef<(event: MouseEvent) => void>(() => undefined)
  clickThroughRef.current = (event: MouseEvent) => {
    const resolveHref = (e: MouseEvent): string | undefined => {
      const extract = (target: EventTarget | null): string | undefined => {
        const node = target as Node | null
        if (!node || typeof node.nodeType !== 'number') return undefined
        const element = node.nodeType === Node.ELEMENT_NODE
          ? (node as Element)
          : node.nodeType === Node.TEXT_NODE
            ? (node as Node).parentElement
            : null
        const anchor = element?.closest?.('a[href]') as HTMLAnchorElement | null
        if (!anchor) return undefined
        return anchor.getAttribute('href') || anchor.href || undefined
      }
      if (typeof e.composedPath === 'function') {
        for (const target of e.composedPath()) {
          const href = extract(target)
          if (href) return href
        }
      }
      return extract(e.target)
    }

    const clickedHref = resolveHref(event)
    if (clickedHref && navigateToHref(clickedHref)) {
      event.preventDefault()
      event.stopPropagation()
      event.stopImmediatePropagation()
      return
    }

    let x = event.x
    let y = event.y
    const target = event.target as (HTMLElement & { ownerDocument?: Document }) | null
    if (target && target.ownerDocument && target.ownerDocument !== document) {
      const iframe = (event.view as Window | null)?.frameElement as HTMLIFrameElement | null
      const wrapper = iframe?.parentElement?.parentElement
      if (iframe && wrapper) {
        const scaleComputed = wrapper.getBoundingClientRect().width / wrapper.offsetWidth
        const rect = iframe.getBoundingClientRect()
        x = rect.left + (event.x * scaleComputed)
        y = rect.top + (event.y * scaleComputed)
      }
    }

    if (event.detail === 1) {
      clickTimerRef.current = window.setTimeout(() => {
        clickTimerRef.current = null
        singleClickRef.current(x, y)
      }, 200)
    } else if (event.detail === 2 && clickTimerRef.current !== null) {
      window.clearTimeout(clickTimerRef.current)
      clickTimerRef.current = null
    }
  }

  const singleClickRef = useRef<(x: number, y: number) => void>(() => undefined)
  singleClickRef.current = (x: number, y: number) => {
    const engine = engineRef.current
    if (!engine) return
    if (verticalScrollRef.current) {
      if (navigationClickRef.current) {
        if (y < window.innerHeight / 4) return engine.previousPage()
        if (y > window.innerHeight * 0.75) return engine.nextPage()
      }
    } else if (navigationClickRef.current) {
      if (x < window.innerWidth / 4) return effectiveDirectionRef.current === 'rtl' ? engine.nextPage() : engine.previousPage()
      if (x > window.innerWidth * 0.75) return effectiveDirectionRef.current === 'rtl' ? engine.previousPage() : engine.nextPage()
    }
    setShowToolbars(value => !value)
  }

  useEffect(() => {
    return () => {
      if (clickTimerRef.current !== null) window.clearTimeout(clickTimerRef.current)
    }
  }, [])

  // Fullscreen lifecycle mirrors the Divina reader: track state, honor the shared
  // always-fullscreen preference, and exit when the reader unmounts.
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
    if (!engineReady || !readerSettings.alwaysFullscreen || !fullscreenEnabled || getReaderFullscreenElement()) return
    void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
  }, [engineReady, readerSettings.alwaysFullscreen, fullscreenEnabled, t])

  useEffect(() => {
    return () => {
      if (getReaderFullscreenElement()) void exitReaderFullscreen().catch(() => undefined)
    }
  }, [])

  useEffect(() => {
    if (!progress.issue) return
    setNotice(t(`reader.issue_${progress.issue}`))
  }, [progress.issue, t])

  useEffect(() => {
    const contextName = contextReadList ? readList.data?.name : undefined
    if (book.data) document.title = contextName ? `Komga - ${contextName} - ${title}` : `Komga - ${title}`
    return () => { document.title = 'Komga' }
  }, [book.data, title, contextReadList, readList.data?.name])

  const flattenedToc = useMemo(() => ({
    toc: tocs.toc ? flattenToc(tocs.toc, 1, 0, currentLocation?.href) : [],
    landmarks: tocs.landmarks ? flattenToc(tocs.landmarks, 1, 0, currentLocation?.href) : [],
    pageList: tocs.pageList ? flattenToc(tocs.pageList, 1, 0, currentLocation?.href) : [],
  }), [tocs, currentLocation?.href])

  const hasToc = flattenedToc.toc.length > 0
  const hasLandmarks = flattenedToc.landmarks.length > 0
  const hasPageList = flattenedToc.pageList.length > 0
  const tocTabs = [
    ...(hasToc ? [{ key: 'toc', entries: flattenedToc.toc }] : []),
    ...(hasLandmarks ? [{ key: 'landmarks', entries: flattenedToc.landmarks }] : []),
    ...(hasPageList ? [{ key: 'pageList', entries: flattenedToc.pageList }] : []),
  ]
  const activeTocTab = Math.min(tocTab, Math.max(tocTabs.length - 1, 0))

  const progressionTotalPercentage = useMemo(() => {
    const value = currentLocation?.locations?.totalProgression
    return value ? `${Math.round(value * 100)}%` : ''
  }, [currentLocation])

  const shortcutsHelp = useMemo<ReaderShortcutHelpCategory[]>(() => {
    const navigation: ReaderShortcutHelpItem[] = isRtl
      ? [
        shortcut('→', 'epubreader.shortcuts.previous'),
        shortcut('←', 'epubreader.shortcuts.next'),
      ]
      : [
        shortcut('←', 'epubreader.shortcuts.previous'),
        shortcut('→', 'epubreader.shortcuts.next'),
      ]
    navigation.push(
      shortcut('CTRL + SPACE', 'epubreader.shortcuts.previous'),
      shortcut('SPACE', 'epubreader.shortcuts.next'),
    )

    const settingsItems: ReaderShortcutHelpItem[] = [
      shortcut('P', 'epubreader.shortcuts.cycle_pagination'),
      shortcut('A', 'epubreader.shortcuts.cycle_viewing_theme'),
      shortcut('+', 'epubreader.shortcuts.font_size_increase'),
      shortcut('-', 'epubreader.shortcuts.font_size_decrease'),
      shortcut('F', 'bookreader.shortcuts.fullscreen'),
    ]
    if (!fixedLayout) settingsItems.unshift(shortcut('V', 'epubreader.shortcuts.scroll'))

    return [
      { title: t('bookreader.shortcuts.reader_navigation'), shortcuts: navigation },
      { title: t('bookreader.shortcuts.settings'), shortcuts: settingsItems },
      {
        title: t('bookreader.shortcuts.menus'),
        shortcuts: [
          shortcut('M', 'bookreader.shortcuts.show_hide_toolbars'),
          shortcut('S', 'bookreader.shortcuts.show_hide_settings'),
          shortcut('T', 'epubreader.shortcuts.show_hide_toc'),
          shortcut('H', 'bookreader.shortcuts.show_hide_help'),
          shortcut('Escape', 'bookreader.shortcuts.close'),
        ],
      },
    ]
  }, [isRtl, fixedLayout, t])

  const appearanceBg = appearanceSuffix(epubSettings.appearance)
  const backgroundColor = appearanceBg === 'night' ? '#000000' : appearanceBg === 'sepia' ? '#faf4e8' : '#ffffff'
  const overlayForeground = appearanceBg === 'night' ? '#dadada' : '#5b5852'

  if (book.isError) {
    return (
      <div className="flex h-dvh flex-col items-center justify-center gap-4 bg-background">
        <h2 className="text-lg font-semibold text-foreground">{t('reader.load_failed')}</h2>
        <p className="text-sm text-muted-foreground">{t('reader.load_failed_hint')}</p>
        <Button variant="ghost" size="icon" onClick={() => navigate('/')} aria-label={t('common.close')}>
          <ArrowLeft className="size-4" />
        </Button>
      </div>
    )
  }

  return (
    <div className="relative h-dvh overflow-hidden" style={{ backgroundColor }}>
      {showToolbars && (
        <header className="fixed inset-x-0 top-0 z-30 flex min-h-12 items-center gap-1 border-b border-border bg-sidebar/95 px-2 pt-[env(safe-area-inset-top)] text-sidebar-foreground shadow-xs backdrop-blur-xs">
          <Button variant="ghost" size="icon-sm" onClick={() => void closeReader()} aria-label={t('common.close')}>
            <ArrowLeft className="size-4" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={!hasToc && !hasLandmarks && !hasPageList}
            onClick={() => setShowToc((value) => !value)}
            aria-label={t('epubreader.shortcuts.show_hide_toc')}
          >
            <ListTree className="size-4" />
          </Button>
          <span className="mx-2 min-w-0 flex-1 truncate text-sm font-medium" title={title}>
            {title}
          </span>
          {!contextReadList && book.data && (
            <Select
              value={readerSettings.nextBookMode}
              onValueChange={(value) => readerSettings.update({ nextBookMode: value as ReaderNextBookMode })}
            >
              <SelectTrigger
                size="sm"
                aria-label={t('bookreader.settings.next_book_mode')}
                className="mr-1 hidden w-[110px] sm:flex"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {READER_NEXT_BOOK_MODES.map((modeOption) => (
                  <SelectItem key={modeOption} value={modeOption}>
                    {t(`bookreader.settings.next_book_mode_${modeOption.replaceAll('-', '_')}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={!fullscreenEnabled}
            onClick={toggleFullscreen}
            aria-label={t('reader.fullscreen')}
          >
            {fullscreen ? <Minimize className="size-4" /> : <Maximize className="size-4" />}
          </Button>
          <Button variant="ghost" size="icon-sm" onClick={() => setShowHelp((value) => !value)} aria-label={t('reader.shortcut_help')}>
            <HelpCircle className="size-4" />
          </Button>
          <Button variant="ghost" size="icon-sm" onClick={() => setShowSettings((value) => !value)} aria-label={t('reader.settings')}>
            <Settings className="size-4" />
          </Button>
        </header>
      )}

      {showToolbars && (
        <footer className="fixed inset-x-0 bottom-0 z-30 flex min-h-12 items-center gap-1 border-t border-border bg-sidebar/95 px-2 pb-[env(safe-area-inset-bottom)] text-sidebar-foreground shadow-xs backdrop-blur-xs">
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => void previousBook()}
            disabled={!siblings.previous.data}
            aria-label={t('reader.previous_book')}
          >
            <Undo2 className="size-4" />
          </Button>
          <div className="flex-1" />
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={!historyCanGoBack}
            onClick={() => engineRef.current?.historyBack()}
            aria-label={t('epubreader.shortcuts.previous')}
          >
            <ChevronLeft className="size-4" />
          </Button>
          {epubSettings.verticalScroll && (
            <span className="mx-3 text-xs tabular-nums">{progressionTotalPercentage}</span>
          )}
          <Button
            variant="ghost"
            size="icon-sm"
            disabled={!historyCanGoForward}
            onClick={() => engineRef.current?.historyForward()}
            aria-label={t('epubreader.shortcuts.next')}
          >
            <ChevronRight className="size-4" />
          </Button>
          <div className="flex-1" />
          <Button variant="ghost" size="icon-sm" onClick={() => void nextBook()} aria-label={t('reader.next_book')}>
            <Redo2 className="size-4" />
          </Button>
        </footer>
      )}

      <Sheet open={showToc} onOpenChange={setShowToc}>
        <SheetContent side="left" showCloseButton={false} className="w-[calc(100vw-50px)] max-w-[500px] p-0">
          {tocTabs.length > 0 && (
            <>
              <Tabs
                value={String(activeTocTab)}
                onValueChange={(next) => setTocTab(Number(next))}
                className="gap-0"
              >
                <TabsList className="grid w-full border-b-0" style={{ gridTemplateColumns: `repeat(${tocTabs.length}, 1fr)` }}>
                  {tocTabs.map((tab, index) => (
                    <TabsTrigger key={tab.key} value={String(index)} aria-label={tab.key}>
                      {tab.key === 'toc' ? (
                        <ListTree className="size-4" />
                      ) : tab.key === 'landmarks' ? (
                        <ChevronUp className="size-4" />
                      ) : (
                        <ChevronDown className="size-4" />
                      )}
                    </TabsTrigger>
                  ))}
                </TabsList>
                <Separator />
                <div className="max-h-[calc(100vh-48px)] overflow-y-auto">
                  {tocTabs.map((tab, index) => (
                    <TabsContent key={tab.key} value={String(index)} forceMount hidden={index !== activeTocTab}>
                      <TocList toc={tab.entries} onGoto={goToEntry} />
                    </TabsContent>
                  ))}
                </div>
              </Tabs>
            </>
          )}
        </SheetContent>
      </Sheet>

      <div id="D2Reader-Container" data-viewer-theme={appearanceBg} className="h-dvh" style={{ backgroundColor }}>
        {/* The engine injects and removes its iframes inside this wrapper, so React
            keeps its children static: the two engine-managed status elements only.
            Loading and error overlays live outside as siblings. */}
        {/* eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-noninteractive-element-interactions */}
        <main
          id="iframe-wrapper"
          tabIndex={-1}
          onClick={(event) => clickThroughRef.current(event.nativeEvent)}
          className="h-dvh"
        >
          <div id="reader-loading" />
          <div id="reader-error" />
        </main>
        {!engineReady && !engineError && (
          <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
            <Spinner className="size-8" />
          </div>
        )}
        {engineError && (
          <div className="absolute inset-0 flex flex-col items-center justify-center gap-4">
            <h2 className="text-lg font-semibold" style={{ color: overlayForeground }}>
              {t('reader.load_failed')}
            </h2>
            <p className="text-sm" style={{ color: overlayForeground }}>
              {t('reader.load_failed_hint')}
            </p>
          </div>
        )}
        {epubSettings.navigationButtons && (
          <>
            <button
              type="button"
              aria-label={t('epubreader.shortcuts.previous')}
              onClick={() => goToPreviousChapter()}
              style={{ top: showToolbars ? 48 : 0 }}
              className="fixed left-1/2 z-10 flex h-6 w-[150px] -translate-x-1/2 cursor-pointer items-center justify-center border-0 bg-neutral-300/25 p-0 text-black"
            >
              <ChevronUp className="size-5" />
            </button>
            <button
              type="button"
              aria-label={t('epubreader.shortcuts.next')}
              onClick={() => goToNextChapter()}
              className="fixed bottom-0 left-1/2 z-10 flex h-6 w-[150px] -translate-x-1/2 cursor-pointer items-center justify-center border-0 bg-neutral-300/25 p-0 text-black"
            >
              <ChevronDown className="size-5" />
            </button>
          </>
        )}
      </div>

      {epubSettings.navigationButtons && (
        <>
          <button
            type="button"
            aria-label={t('epubreader.shortcuts.previous')}
            onClick={() => {
              if (isRtl) engineRef.current?.nextPage()
              else engineRef.current?.previousPage()
            }}
            className="fixed left-0 top-1/2 z-10 flex h-[100px] w-7 -translate-y-1/2 cursor-pointer items-center justify-center border-0 bg-neutral-300/25 p-0 text-black"
          >
            <ChevronLeft className="size-5" />
          </button>
          <button
            type="button"
            aria-label={t('epubreader.shortcuts.next')}
            onClick={() => {
              if (isRtl) engineRef.current?.previousPage()
              else engineRef.current?.nextPage()
            }}
            className="fixed right-0 top-1/2 z-10 flex h-[100px] w-7 -translate-y-1/2 cursor-pointer items-center justify-center border-0 bg-neutral-300/25 p-0 text-black"
          >
            <ChevronRight className="size-5" />
          </button>
        </>
      )}

      {!epubSettings.verticalScroll && engineReady && (
        <div
          className="fixed bottom-0 z-10 flex w-full px-4 py-1 text-xs"
          style={{ backgroundColor, color: overlayForeground }}
        >
          <span className="min-w-0 flex-1 truncate">
            {t('epubreader.page_of', { page: progressionPage ?? '—', count: progressionPageCount ?? '—' })}
            {` (${progressionTitle || t('epubreader.current_chapter')})`}
          </span>
          <span>{progressionTotalPercentage}</span>
        </div>
      )}

      <EpubSettingsDrawer
        open={showSettings}
        value={{
          direction: epubSettings.direction,
          alwaysFullscreen: readerSettings.alwaysFullscreen,
          navigationClick: epubSettings.navigationClick,
          navigationButtons: epubSettings.navigationButtons,
          nextBookMode: readerSettings.nextBookMode,
          fontFamily: epubSettings.fontFamily,
          appearance: epubSettings.appearance,
          verticalScroll: epubSettings.verticalScroll,
          columnCount: epubSettings.columnCount,
          fontSize: epubSettings.fontSize,
          lineHeight: epubSettings.lineHeight,
          pageMargins: epubSettings.pageMargins,
        }}
        fixedLayout={fixedLayout}
        fontFamilies={fontFamilyOptions}
        showNextBookMode={!contextReadList}
        fullscreenEnabled={fullscreenEnabled}
        onClose={() => setShowSettings(false)}
        onChange={(patch) => {
          const { alwaysFullscreen, nextBookMode, ...epubPatch } = patch
          if (Object.keys(epubPatch).length > 0) epubSettings.update(epubPatch)
          const readerPatch: { alwaysFullscreen?: boolean; nextBookMode?: ReaderNextBookMode } = {}
          if (alwaysFullscreen !== undefined) readerPatch.alwaysFullscreen = alwaysFullscreen
          if (nextBookMode !== undefined) readerPatch.nextBookMode = nextBookMode
          if (Object.keys(readerPatch).length > 0) readerSettings.update(readerPatch)
          if (alwaysFullscreen === true && !getReaderFullscreenElement()) {
            void requestReaderFullscreen().catch(() => setNotice(t('reader.fullscreen_blocked')))
          } else if (alwaysFullscreen === false && getReaderFullscreenElement()) {
            void exitReaderFullscreen().catch(() => undefined)
          }
        }}
      />

      <ShortcutHelpDialog open={showHelp} categories={shortcutsHelp} onClose={() => setShowHelp(false)} />
    </div>
  )
}
