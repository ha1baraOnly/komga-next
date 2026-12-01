import { useCallback, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from 'react'

import { dragTargetIndex, moveItem, rowShift } from '@/lib/dragSort'

export interface DragSortState {
  /** Index the drag started from. */
  from: number
  /** Current drop target index. */
  target: number
  /** Pointer displacement in px applied to the dragged row's transform. */
  dy: number
}

interface UseDragSortOptions<T> {
  items: T[]
  onReorder: (items: T[]) => void
}

/**
 * Fixed-row-height drag sorting driven by a handle. The handle element must
 * measure the row height once at drag start; the list renders rows with
 * `rowStyle(index)` transforms so rows step aside while the dragged row follows
 * the pointer. Also exposes keyboard reordering on the handle (ArrowUp/Down)
 * which legacy vuedraggable never had.
 */
export function useDragSort<T>({ items, onReorder }: UseDragSortOptions<T>) {
  const [drag, setDrag] = useState<DragSortState | null>(null)
  const sessionRef = useRef<{ pointerId: number; rowHeight: number; startY: number; from: number } | null>(null)

  const endDrag = useCallback(
    (commit: boolean) => {
      const session = sessionRef.current
      const current = drag
      sessionRef.current = null
      setDrag(null)
      if (commit && session && current && current.from !== current.target) {
        onReorder(moveItem(items, current.from, current.target))
      }
    },
    [drag, items, onReorder],
  )

  const handleProps = useCallback(
    (index: number) => ({
      onPointerDown: (event: ReactPointerEvent<HTMLElement>) => {
        if (event.button !== 0) return
        const handle = event.currentTarget
        const row = handle.closest('[data-drag-row]')
        const rowHeight = row?.getBoundingClientRect().height ?? 0
        if (rowHeight <= 0) return
        sessionRef.current = { pointerId: event.pointerId, rowHeight, startY: event.clientY, from: index }
        handle.setPointerCapture(event.pointerId)
        setDrag({ from: index, target: index, dy: 0 })
        event.preventDefault()
      },
      onPointerMove: (event: ReactPointerEvent<HTMLElement>) => {
        const session = sessionRef.current
        if (!session || session.pointerId !== event.pointerId) return
        const dy = event.clientY - session.startY
        const target = dragTargetIndex(session.from, dy, session.rowHeight, items.length)
        setDrag((current) => (current && current.dy === dy && current.target === target ? current : { from: session.from, target, dy }))
      },
      onPointerUp: (event: ReactPointerEvent<HTMLElement>) => {
        const session = sessionRef.current
        if (!session || session.pointerId !== event.pointerId) return
        endDrag(true)
      },
      onPointerCancel: () => endDrag(false),
      onKeyDown: (event: ReactKeyboardEvent<HTMLElement>) => {
        const key = event.key
        if (key !== 'ArrowUp' && key !== 'ArrowDown') return
        const target = index + (key === 'ArrowUp' ? -1 : 1)
        if (target < 0 || target >= items.length) return
        onReorder(moveItem(items, index, target))
        event.preventDefault()
      },
    }),
    [endDrag, items, onReorder],
  )

  /** Transform style for row `index` while dragging; undefined outside a drag. */
  const rowStyle = useCallback(
    (index: number): { transform?: string; transition?: string; zIndex?: number; position?: 'relative' } => {
      if (!drag) return {}
      if (index === drag.from) {
        return { transform: `translateY(${drag.dy}px)`, zIndex: 2, position: 'relative' }
      }
      const shift = rowShift(index, drag.from, drag.target)
      if (shift === 0) return {}
      // Rows step aside by exactly one row height; the measured height is not
      // retained after drag end, so use percentage of the row itself.
      return { transform: `translateY(${shift * 100}%)`, transition: 'transform 120ms ease' }
    },
    [drag],
  )

  return { drag, handleProps, rowStyle }
}
