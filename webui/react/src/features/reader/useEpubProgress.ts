import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { Locator, ReadingPosition } from '@d-i-t-a/reader'

import { readerProgressOutbox } from '@/api/readerProgress'
import { createR2Progression, r2ProgressionToReadingPosition } from '@/lib/readium'
import type { ReaderProgressSession } from '@/lib/readerProgress'

export type EpubProgressStatus = 'idle' | 'loading' | 'ready' | 'error'
export type EpubProgressIssue = 'conflict' | 'denied' | 'unavailable' | 'storage' | 'paused'

export interface EpubProgress {
  status: EpubProgressStatus
  /** Reading position restored from the server/local snapshot for the current setup. */
  restorePosition?: ReadingPosition
  issue?: EpubProgressIssue
  /** Increments for every completed prepare so the engine owner can key engine reloads. */
  setupId: number
  /**
   * Clones the locator/device/timestamp synchronously into the outbox and schedules
   * the debounced send; capture itself never waits for the timer.
   */
  captureLocation: (location: Locator) => void
  flush: () => Promise<void>
}

const FLUSH_DEBOUNCE_MS = 500

export function useEpubProgress(bookId: string, userId: string | undefined, incognito: boolean): EpubProgress {
  const [status, setStatus] = useState<EpubProgressStatus>('idle')
  const [restorePosition, setRestorePosition] = useState<ReadingPosition | undefined>(undefined)
  const [issue, setIssue] = useState<EpubProgressIssue | undefined>(undefined)
  const [setupId, setSetupId] = useState(0)

  const sessionRef = useRef<ReaderProgressSession | null>(null)
  const timerRef = useRef<number | null>(null)
  const generationRef = useRef(0)
  const [resync, setResync] = useState(0)

  const clearTimer = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }
  }

  useEffect(() => {
    if (!bookId || !userId) return
    const generation = ++generationRef.current
    clearTimer()
    sessionRef.current = null
    setStatus('loading')
    setIssue(undefined)
    readerProgressOutbox.confirm(userId)

    let cancelled = false
    let unsubscribeIssue = () => undefined as void
    let unsubscribeAuth = () => undefined as void

    void (async () => {
      try {
        const prepared = await readerProgressOutbox.prepare(bookId)
        if (cancelled || generation !== generationRef.current) return
        sessionRef.current = prepared.session
        setRestorePosition(r2ProgressionToReadingPosition(prepared.state.progression ?? undefined, bookId))
        setStatus('ready')
        setSetupId(value => value + 1)
        unsubscribeIssue = readerProgressOutbox.subscribe(bookId, next => {
          if (next === 'authentication') return
          setIssue(next === 'conflict' ? 'conflict' : 'denied')
          setResync(value => value + 1)
        })
        unsubscribeAuth = readerProgressOutbox.subscribeAuthentication(state => {
          if (state.userId) {
            setResync(value => value + 1)
          } else {
            sessionRef.current = null
            setStatus('error')
            setIssue('paused')
          }
        })
      } catch {
        if (cancelled || generation !== generationRef.current) return
        setRestorePosition(undefined)
        setStatus('error')
        setIssue('unavailable')
      }
    })()

    return () => {
      cancelled = true
      unsubscribeIssue()
      unsubscribeAuth()
      clearTimer()
      sessionRef.current = null
      void readerProgressOutbox.flush(bookId)
    }
  }, [bookId, userId, resync])

  const captureLocation = useCallback((location: Locator) => {
    if (incognito || !sessionRef.current) return
    const progression = createR2Progression(location)
    const operationId = readerProgressOutbox.capture(sessionRef.current, 'epub', progression)
    if (!operationId) {
      if (readerProgressOutbox.lastIssue === 'capacity') setIssue('storage')
      return
    }
    if (timerRef.current === null) {
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null
        void readerProgressOutbox.flush(bookId)
      }, FLUSH_DEBOUNCE_MS)
    }
  }, [bookId, incognito])

  const flush = useCallback(async () => {
    clearTimer()
    if (incognito) return
    await readerProgressOutbox.flush(bookId)
  }, [bookId, incognito])

  return useMemo(
    () => ({ status, restorePosition, issue, setupId, captureLocation, flush }),
    [status, restorePosition, issue, setupId, captureLocation, flush],
  )
}
