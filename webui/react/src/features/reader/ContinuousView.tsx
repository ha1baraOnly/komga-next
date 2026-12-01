import { memo, useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'

import type { SpreadPage } from '@/lib/bookSpreads'
import { isReaderNavigationKey } from '@/lib/divinaPageIntent'
import type { ContinuousScale } from '@/stores/readerStore'

export type ScrollRequest =
  | { kind: 'page'; page: number; id: number }
  | { kind: 'step'; delta: number; id: number }

interface ContinuousViewProps {
  pages: SpreadPage[]
  page: number
  scale: ContinuousScale
  sidePadding: number
  pageMargin: number
  animations: boolean
  scrollRequest?: ScrollRequest
  onPageChange: (page: number) => void
  onUserScroll: () => void
  onMenu: () => void
  onPreviousBoundary: () => void
  onNextBoundary: () => void
}

interface ContinuousPageItemProps {
  item: SpreadPage
  eager: boolean
  admitted: boolean
  priority: 'high' | 'low'
  scale: ContinuousScale
  pageMargin: number
  first: boolean
  estimatedAspect: number
  registerRef: (page: number, node: HTMLElement | null) => void
}

const ContinuousPageItem = memo(function ContinuousPageItem({
  item,
  eager,
  admitted,
  priority,
  scale,
  pageMargin,
  first,
  estimatedAspect,
  registerRef,
}: ContinuousPageItemProps) {
  const [admittedUrl, setAdmittedUrl] = useState(admitted ? item.url : null)
  if (admitted && admittedUrl !== item.url) setAdmittedUrl(item.url)
  const refCallback = useCallback(
    (node: HTMLElement | null) => registerRef(item.number, node),
    [item.number, registerRef],
  )
  const hasDimensions = Boolean(item.width && item.height)
  const width = item.width ?? 0
  const height = item.height ?? 0
  return (
    <div
      ref={refCallback}
      data-page={item.number}
      style={{ marginBlock: first ? 0 : `${pageMargin}px` }}
      className="flex justify-center"
    >
      <img
        src={admittedUrl === item.url ? item.url : undefined}
        alt={`Page ${item.number}`}
        loading={eager ? 'eager' : 'lazy'}
        fetchPriority={priority}
        decoding="async"
        draggable={false}
        style={{
          display: 'block',
          width: scale === 'width' ? '100%' : hasDimensions ? `${width}px` : '100%',
          height: 'auto',
          aspectRatio: hasDimensions ? `${width} / ${height}` : `auto ${estimatedAspect}`,
          maxWidth: '100%',
          userSelect: 'none',
        }}
      />
    </div>
  )
})

export function ContinuousView({
  pages,
  page,
  scale,
  sidePadding,
  pageMargin,
  animations,
  scrollRequest,
  onPageChange,
  onUserScroll,
  onMenu,
  onPreviousBoundary,
  onNextBoundary,
}: ContinuousViewProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const pageRefs = useRef(new Map<number, HTMLElement>())
  const [completedSource, setCompletedSource] = useState<SpreadPage[] | null>(null)
  const prefetch = completedSource === pages
  const [initialVisible, setInitialVisible] = useState<{ source: SpreadPage[]; numbers: Set<number> } | null>(null)
  const registerRef = useCallback((pageNumber: number, node: HTMLElement | null) => {
    if (node) pageRefs.current.set(pageNumber, node)
    else pageRefs.current.delete(pageNumber)
  }, [])
  const aspectStats = useRef({ sum: 0, count: 0 })
  const [estimatedAspect, setEstimatedAspect] = useState(0.7)
  const frameRef = useRef<number | null>(null)
  const pageRef = useRef(page)
  const consumedScrollRequestRef = useRef(0)
  const pinRef = useRef<{ page: number; expiresAt: number } | null>(null)
  pageRef.current = page

  const handleScroll = () => {
    if (frameRef.current !== null) return
    frameRef.current = window.requestAnimationFrame(() => {
      frameRef.current = null
      const container = containerRef.current
      if (!container) return
      const anchor = container.scrollTop + container.clientHeight * 0.4
      let best = pageRef.current
      let bestDistance = Number.POSITIVE_INFINITY
      for (const [number, node] of pageRefs.current) {
        const center = node.offsetTop + node.offsetHeight / 2
        const distance = Math.abs(center - anchor)
        if (distance < bestDistance) {
          bestDistance = distance
          best = number
        }
      }
      if (best !== pageRef.current) onPageChange(best)
    })
  }

  const scrollPageToTop = useCallback((target: number) => {
    const container = containerRef.current
    const node = pageRefs.current.get(target)
    if (!container || !node) return false
    if (Math.abs(container.scrollTop - node.offsetTop) > 1) {
      container.scrollTo({ top: node.offsetTop, behavior: 'auto' })
    }
    return true
  }, [])

  const pinPage = useCallback(
    (target: number) => {
      if (scrollPageToTop(target)) pinRef.current = { page: target, expiresAt: performance.now() + 3000 }
    },
    [scrollPageToTop],
  )

  const scrollStep = useCallback(
    (delta: number) => {
      pinRef.current = null
      const container = containerRef.current
      if (!container) return
      onUserScroll()
      const step = container.clientHeight * 0.95 * delta
      const atTop = container.scrollTop <= 0 && delta < 0
      const atBottom = container.scrollTop + container.clientHeight >= container.scrollHeight - 1 && delta > 0
      if (atTop) onPreviousBoundary()
      else if (atBottom) onNextBoundary()
      else container.scrollBy({ top: step, behavior: animations ? 'smooth' : 'auto' })
    },
    [animations, onPreviousBoundary, onNextBoundary, onUserScroll],
  )

  const handleClick = (event: MouseEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    const bounds = event.currentTarget.getBoundingClientRect()
    const y = (event.clientY - bounds.top) / Math.max(bounds.height, 1)
    if (y < 0.25) scrollStep(-1)
    else if (y > 0.75) scrollStep(1)
    else onMenu()
  }

  useEffect(() => {
    return () => {
      if (frameRef.current !== null) window.cancelAnimationFrame(frameRef.current)
    }
  }, [])

  useEffect(() => {
    const container = containerRef.current
    if (!container) return undefined
    const realign = () => {
      const pin = pinRef.current
      if (!pin) return
      if (performance.now() > pin.expiresAt) {
        pinRef.current = null
        return
      }
      scrollPageToTop(pin.page)
    }
    const measure = (event: Event) => {
      realign()
      const img = event.target
      if (!(img instanceof HTMLImageElement) || !img.naturalWidth || !img.naturalHeight) return
      const stats = aspectStats.current
      stats.sum += img.naturalWidth / img.naturalHeight
      stats.count += 1
      const estimate = stats.sum / stats.count
      setEstimatedAspect((current) => (Math.abs(current - estimate) > 0.001 ? estimate : current))
    }
    const cancel = () => {
      pinRef.current = null
    }
    const beginUserScroll = () => {
      cancel()
      onUserScroll()
    }
    const pointerDown = (event: PointerEvent) => {
      cancel()
      if (event.target !== container) return
      const bounds = container.getBoundingClientRect()
      const x = event.clientX - bounds.left - container.clientLeft
      if (x < 0 || x >= container.clientWidth) onUserScroll()
    }
    const pointerMove = (event: PointerEvent) => {
      if (event.buttons !== 0) beginUserScroll()
    }
    const keyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && isReaderNavigationKey(event.key)) beginUserScroll()
    }
    container.addEventListener('load', measure, true)
    container.addEventListener('error', realign, true)
    container.addEventListener('wheel', beginUserScroll, { passive: true })
    container.addEventListener('touchstart', cancel, { passive: true })
    container.addEventListener('touchmove', beginUserScroll, { passive: true })
    container.addEventListener('pointerdown', pointerDown, { passive: true })
    container.addEventListener('pointermove', pointerMove, { passive: true })
    container.addEventListener('keydown', keyDown)
    return () => {
      container.removeEventListener('load', measure, true)
      container.removeEventListener('error', realign, true)
      container.removeEventListener('wheel', beginUserScroll)
      container.removeEventListener('touchstart', cancel)
      container.removeEventListener('touchmove', beginUserScroll)
      container.removeEventListener('pointerdown', pointerDown)
      container.removeEventListener('pointermove', pointerMove)
      container.removeEventListener('keydown', keyDown)
    }
  }, [scrollPageToTop, onUserScroll])

  useEffect(() => {
    const container = containerRef.current
    if (!container || !scrollRequest || consumedScrollRequestRef.current === scrollRequest.id) return
    consumedScrollRequestRef.current = scrollRequest.id
    if (scrollRequest.kind === 'page') pinPage(scrollRequest.page)
    else scrollStep(scrollRequest.delta)
  }, [scrollRequest, scrollStep, pinPage])

  useEffect(() => {
    const container = containerRef.current
    if (!container || prefetch) return
    let disposed = false
    const visibleImages = () => {
      const bounds = container.getBoundingClientRect()
      return [...container.querySelectorAll<HTMLImageElement>('[data-page] img')].filter((image) => {
        const number = Number(image.parentElement?.dataset.page)
        const rect = image.getBoundingClientRect()
        return (
          number === page ||
          (rect.bottom > bounds.top &&
            rect.top < bounds.bottom &&
            rect.right > bounds.left &&
            rect.left < bounds.right)
        )
      })
    }
    const update = () => {
      if (disposed) return
      const images = visibleImages()
      const numbers = new Set(images.map((image) => Number(image.parentElement?.dataset.page)))
      setInitialVisible((current) =>
        current?.source === pages &&
        current.numbers.size === numbers.size &&
        [...numbers].every((number) => current.numbers.has(number))
          ? current
          : { source: pages, numbers },
      )
      if (!images.length || images.some((image) => !image.getAttribute('src') || !image.complete)) return
      const sources = images.map((image) => image.src)
      void Promise.all(images.map((image) => image.decode().catch(() => undefined))).then(() => {
        const current = visibleImages()
        if (
          !disposed &&
          current.length === images.length &&
          current.every((image, index) => image === images[index] && image.src === sources[index] && image.complete)
        ) {
          setCompletedSource(pages)
        }
      })
    }
    const observer = new IntersectionObserver(update, { root: container, threshold: 0 })
    for (const node of pageRefs.current.values()) observer.observe(node)
    container.addEventListener('load', update, true)
    container.addEventListener('error', update, true)
    update()
    return () => {
      disposed = true
      observer.disconnect()
      container.removeEventListener('load', update, true)
      container.removeEventListener('error', update, true)
    }
  }, [pages, page, prefetch, initialVisible, scale, sidePadding, pageMargin, estimatedAspect, scrollRequest])

  return (
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Reader root handles keyboard navigation globally.
    <div onClick={handleClick} className="absolute inset-0">
      <div
        ref={containerRef}
        onScroll={handleScroll}
        className="absolute inset-0 overflow-x-hidden overflow-y-auto overscroll-contain"
      >
        <div className="flex flex-col" style={{ paddingInline: `${sidePadding}%` }}>
          {pages.map((item, index) => (
            <ContinuousPageItem
              key={item.number}
              item={item}
              eager={
                Math.abs(item.number - page) <= 2 ||
                (!prefetch && initialVisible?.source === pages && initialVisible.numbers.has(item.number))
              }
              admitted={
                prefetch ||
                item.number === page ||
                (initialVisible?.source === pages && initialVisible.numbers.has(item.number))
              }
              priority={
                item.number === page ||
                (!prefetch && initialVisible?.source === pages && initialVisible.numbers.has(item.number))
                  ? 'high'
                  : 'low'
              }
              scale={scale}
              pageMargin={pageMargin}
              first={index === 0}
              estimatedAspect={item.width && item.height ? 1 : estimatedAspect}
              registerRef={registerRef}
            />
          ))}
        </div>
      </div>
    </div>
  )
}
