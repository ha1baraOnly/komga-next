import { useEffect, useMemo, useRef, type SyntheticEvent } from 'react'

import { LongPressTracker } from '@/lib/longPress'

interface UseLongPressOptions {
  /** Called once when the gesture completes. Consumed through a ref, so the latest render wins. */
  onFire: (() => void) | undefined
  ms?: number
}

interface LongPressHandlers {
  onPointerDown: (event: React.PointerEvent) => void
  onPointerMove: (event: React.PointerEvent) => void
  onPointerUp: () => void
  onPointerCancel: () => void
  onPointerLeave: () => void
  /** preventDefault exactly when the context menu would stem from this gesture; mouse right-click is unaffected. */
  onContextMenu: (event: SyntheticEvent) => void
  /** One-shot check for the click handler: swallow the click synthesized on release after a fire. */
  consumeClickSuppression: () => boolean
}

/**
 * Binds a {@link LongPressTracker} to React props. The tracker instance persists for the
 * component's lifetime; only the fire callback is refreshed per render.
 */
export function useLongPress({ onFire, ms }: UseLongPressOptions): LongPressHandlers {
  const fireRef = useRef(onFire)
  fireRef.current = onFire

  const tracker = useMemo(() => new LongPressTracker(() => fireRef.current?.(), ms), [ms])

  useEffect(() => () => tracker.dispose(), [tracker])

  return useMemo(
    () => ({
      onPointerDown: (event) => {
        if (!fireRef.current) return
        tracker.start(event.clientX, event.clientY, event.button)
      },
      onPointerMove: (event) => tracker.move(event.clientX, event.clientY),
      onPointerUp: () => tracker.end(),
      onPointerCancel: () => tracker.end(),
      onPointerLeave: () => tracker.end(),
      onContextMenu: (event) => {
        if (tracker.suppressingContextMenu) event.preventDefault()
      },
      consumeClickSuppression: () => tracker.consumeClickSuppression(),
    }),
    [tracker],
  )
}
