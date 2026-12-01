import { useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type MouseEvent } from 'react'

import { toSpreadIndex, type SpreadPage } from '@/lib/bookSpreads'
import type { PagedScale } from '@/stores/readerStore'

type PagedDirection = 'LEFT_TO_RIGHT' | 'RIGHT_TO_LEFT' | 'VERTICAL'

const PRELOAD_SPREAD_DISTANCE = 2

interface PagedViewProps {
  spreads: SpreadPage[][]
  page: number
  direction: PagedDirection
  scale: PagedScale
  animations: boolean
  onPrevious: () => void
  onNext: () => void
  onMenu: () => void
}

function spreadKey(spread: SpreadPage[], index: number): string {
  return `${index}:${spread.map((item) => `${item.number}:${item.url}`).join('|')}`
}

function imageStyle(scale: PagedScale, double: boolean): CSSProperties {
  const base: CSSProperties = {
    objectFit: 'contain',
    objectPosition: 'center',
    display: 'block',
    userSelect: 'none',
    flexShrink: 0,
  }
  switch (scale) {
    case 'width':
      return { ...base, width: double ? '50vw' : '100vw', minHeight: '100vh', height: 'auto', alignSelf: 'flex-start' }
    case 'width-shrink-only':
      return { ...base, maxWidth: double ? '50vw' : '100vw', width: 'auto', height: 'auto', alignSelf: 'flex-start' }
    case 'height':
      return { ...base, height: '100vh', width: 'auto', maxWidth: 'none' }
    case 'original':
      return { ...base, width: 'auto', height: 'auto', maxWidth: 'none', maxHeight: 'none' }
    case 'screen':
    default:
      return double ? { ...base, maxWidth: '50vw', height: '100vh' } : { ...base, width: '100vw', height: '100vh' }
  }
}

interface PagedSlideProps {
  spread: SpreadPage[]
  scale: PagedScale
  reverse: boolean
  active: boolean
  prefetch: boolean
  transform: string
  animated: boolean
}

function PagedSlide({ spread, scale, reverse, active, prefetch, transform, animated }: PagedSlideProps) {
  const [admitted, setAdmitted] = useState(active || prefetch)
  if (!admitted && (active || prefetch)) setAdmitted(true)
  const scrollRef = useRef<HTMLDivElement | null>(null)

  useLayoutEffect(() => {
    if (active) scrollRef.current?.scrollTo({ top: 0, left: 0, behavior: 'auto' })
  }, [active])

  return (
    <div
      aria-hidden={!active}
      data-active-spread={active ? 'true' : undefined}
      style={{ transform }}
      className={`absolute inset-0 overflow-hidden will-change-transform ${
        animated
          ? 'transition-transform duration-[180ms] ease-in-out motion-reduce:transition-none'
          : 'transition-none'
      } ${active ? 'pointer-events-auto' : 'pointer-events-none'}`}
    >
      <div
        ref={scrollRef}
        style={{ direction: reverse ? 'rtl' : 'ltr' }}
        className="absolute inset-0 overflow-auto overscroll-contain"
      >
        <div
          style={{ direction: 'ltr' }}
          className={`flex min-h-full min-w-full w-max justify-center gap-0 ${reverse ? 'flex-row-reverse' : 'flex-row'} ${
            scale === 'width' || scale === 'width-shrink-only' || scale === 'original'
              ? 'items-start'
              : 'items-center'
          }`}
        >
          {spread.map((item, index) =>
            item.number === 0 ? (
              <div key={`empty-${index}`} style={{ flex: spread.length > 1 ? '0 0 50vw' : '0 0 100vw', height: '100%' }} />
            ) : (
              <img
                key={`page-${index}`}
                src={admitted ? item.url : undefined}
                alt={`Page ${item.number}`}
                loading="eager"
                fetchPriority={active ? 'high' : 'low'}
                decoding="async"
                draggable={false}
                style={imageStyle(scale, spread.length > 1)}
              />
            ),
          )}
        </div>
      </div>
    </div>
  )
}

export function PagedView({ spreads, page, direction, scale, animations, onPrevious, onNext, onMenu }: PagedViewProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const [completedSource, setCompletedSource] = useState<SpreadPage[][] | null>(null)
  const prefetch = completedSource === spreads
  const spreadIndex = toSpreadIndex(spreads, page)

  useEffect(() => {
    const container = containerRef.current
    if (!container || prefetch) return
    let disposed = false
    const release = () => {
      if (disposed) return
      const images = [...container.querySelectorAll<HTMLImageElement>('[data-active-spread="true"] img')]
      if (!images.length || images.some((image) => !image.getAttribute('src') || !image.complete)) return
      const sources = images.map((image) => image.src)
      void Promise.all(images.map((image) => image.decode().catch(() => undefined))).then(() => {
        if (!disposed && images.every((image, index) => image.src === sources[index] && image.complete)) {
          setCompletedSource(spreads)
        }
      })
    }
    container.addEventListener('load', release, true)
    container.addEventListener('error', release, true)
    release()
    return () => {
      disposed = true
      container.removeEventListener('load', release, true)
      container.removeEventListener('error', release, true)
    }
  }, [spreads, spreadIndex, prefetch])

  const reverse = direction === 'RIGHT_TO_LEFT'
  const vertical = direction === 'VERTICAL'
  const renderedIndexes = useMemo(() => {
    const indexes: number[] = []
    for (
      let index = spreadIndex - PRELOAD_SPREAD_DISTANCE;
      index <= spreadIndex + PRELOAD_SPREAD_DISTANCE;
      index += 1
    ) {
      if (index >= 0 && index < spreads.length) indexes.push(index)
    }
    return indexes
  }, [spreadIndex, spreads.length])

  const handleClick = (event: MouseEvent<HTMLDivElement>) => {
    if (event.button !== 0) return
    const bounds = event.currentTarget.getBoundingClientRect()
    const x = (event.clientX - bounds.left) / Math.max(bounds.width, 1)
    const y = (event.clientY - bounds.top) / Math.max(bounds.height, 1)
    if (vertical) {
      if (y < 0.25) onPrevious()
      else if (y > 0.75) onNext()
      else onMenu()
    } else if (x < 0.25) {
      if (reverse) onNext()
      else onPrevious()
    } else if (x > 0.75) {
      if (reverse) onPrevious()
      else onNext()
    } else {
      onMenu()
    }
  }

  return (
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Reader root handles keyboard navigation globally.
    <div ref={containerRef} onClick={handleClick} className="absolute inset-0 overflow-hidden">
      {renderedIndexes.map((index) => {
        const spread = spreads[index]
        const offset = index - spreadIndex
        const visualOffset = vertical ? offset : reverse ? -offset : offset
        const transform = vertical ? `translateY(${visualOffset * 100}%)` : `translateX(${visualOffset * 100}%)`
        return (
          <PagedSlide
            key={spreadKey(spread, index)}
            spread={spread}
            scale={scale}
            reverse={reverse}
            active={index === spreadIndex}
            prefetch={prefetch}
            transform={transform}
            animated={animations}
          />
        )
      })}
    </div>
  )
}
