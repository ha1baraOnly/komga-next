import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'

import { queryKeys } from '@/api/queryKeys'
import {
  SSE_EVENT_TYPES,
  createInvalidationCoalescer,
  createFlushScheduler,
  applyInvalidationPlan,
  parseSsePayload,
} from '@/lib/sseInvalidation'
import { apiUrl } from '@/lib/urls'

/**
 * Coalescing window for SSE invalidations (legacy `throttle(..., 1000)` parity).
 * Isolated events apply on the leading edge so single edits stay responsive;
 * bursts (library scans) collapse into at most one flush per window.
 */
const FLUSH_WINDOW_MS = 1000

/** Subscribes to the Komga SSE stream and invalidates the matching query domains. */
export function useSseInvalidation(enabled: boolean): void {
  const queryClient = useQueryClient()

  useEffect(() => {
    if (!enabled) return
    const source = new EventSource(apiUrl('/sse/v1/events'), { withCredentials: true })

    const coalescer = createInvalidationCoalescer()
    const scheduler = createFlushScheduler(() => { void applyInvalidationPlan(queryClient, coalescer.drain()) }, FLUSH_WINDOW_MS)

    const listeners: { type: string; handler: (event: Event) => void }[] = []
    for (const type of SSE_EVENT_TYPES) {
      const handler = (event: Event) => {
        coalescer.push(type, parseSsePayload((event as MessageEvent).data))
        scheduler.schedule()
      }
      source.addEventListener(type, handler)
      listeners.push({ type, handler })
    }

    const sessionExpired = () => {
      queryClient.setQueryData(queryKeys.users.me, null)
    }
    source.addEventListener('SessionExpired', sessionExpired)
    listeners.push({ type: 'SessionExpired', handler: sessionExpired })

    return () => {
      for (const listener of listeners) source.removeEventListener(listener.type, listener.handler)
      scheduler.cancel()
      source.close()
    }
  }, [enabled, queryClient])
}
