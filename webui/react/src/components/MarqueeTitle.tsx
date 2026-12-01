import { useEffect, useRef, useState, type ComponentProps, type ElementType, type Ref } from 'react'

import { useMediaQuery } from '@/lib/useMediaQuery'
import { cn } from '@/lib/utils'

export interface MarqueeTitleProps extends Omit<ComponentProps<'div'>, 'ref'> {
  text: string
  /** `scroll` (default) loops overflowing text like the reader title; `ellipsis` clips it. */
  overflow?: 'scroll' | 'ellipsis'
  as?: ElementType
  /** Applied to the inner text element. */
  textClassName?: string
  ref?: Ref<HTMLDivElement>
}

/**
 * Shared overflow-aware title. In `scroll` mode it measures the hidden width and loops the
 * text with the Web Animations API (pausing at both ends, respecting reduced motion); in
 * `ellipsis` mode it renders a plain clipped single line. Extra props land on the root so
 * the component can sit inside a Tooltip.
 */
export function MarqueeTitle({
  text,
  overflow = 'scroll',
  as: TextTag = 'span',
  className,
  textClassName,
  ref,
  onMouseEnter,
  onMouseLeave,
  onFocus,
  onBlur,
  ...rest
}: MarqueeTitleProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const textRef = useRef<HTMLElement | null>(null)
  const [distance, setDistance] = useState(0)
  const [active, setActive] = useState(false)
  const reduceMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const scroll = overflow === 'scroll'

  useEffect(() => {
    if (!scroll || !active || reduceMotion) return
    const container = containerRef.current
    const textEl = textRef.current
    if (!container || !textEl) return

    const measure = () => {
      const nextDistance = Math.max(0, Math.ceil(textEl.scrollWidth - container.clientWidth))
      setDistance((current) => (Math.abs(current - nextDistance) > 1 ? nextDistance : current))
    }

    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(container)
    observer.observe(textEl)
    return () => observer.disconnect()
  }, [text, scroll, active, reduceMotion])

  useEffect(() => {
    if (!scroll || !active) return
    const textEl = textRef.current
    if (!textEl || distance <= 0 || reduceMotion) return

    const duration = Math.max(6000, Math.min(18000, distance * 45))
    const animation = textEl.animate(
      [
        { transform: 'translateX(0)', offset: 0 },
        { transform: 'translateX(0)', offset: 0.16 },
        { transform: `translateX(${-distance}px)`, offset: 0.48 },
        { transform: `translateX(${-distance}px)`, offset: 0.6 },
        { transform: 'translateX(0)', offset: 0.94 },
        { transform: 'translateX(0)', offset: 1 },
      ],
      { duration, iterations: Infinity, easing: 'linear' },
    )
    return () => animation.cancel()
  }, [text, distance, reduceMotion, scroll, active])

  return (
    <div
      ref={(node: HTMLDivElement | null) => {
        containerRef.current = node
        if (typeof ref === 'function') ref(node)
        else if (ref) ref.current = node
      }}
      className={cn('min-w-0 overflow-hidden', className)}
      onMouseEnter={(event) => {
        setActive(true)
        onMouseEnter?.(event)
      }}
      onMouseLeave={(event) => {
        setActive(false)
        onMouseLeave?.(event)
      }}
      onFocus={(event) => {
        setActive(true)
        onFocus?.(event)
      }}
      onBlur={(event) => {
        setActive(false)
        onBlur?.(event)
      }}
      {...rest}
    >
      <TextTag
        ref={textRef}
        className={cn(
          'text-sm',
          scroll
            ? 'inline-block whitespace-nowrap'
            : 'block truncate',
          scroll && distance > 0 && active && 'will-change-transform',
          textClassName,
        )}
      >
        {text}
      </TextTag>
    </div>
  )
}
