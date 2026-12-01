import { useCallback, useEffect, useMemo, useRef, useState } from 'react'

import { readerProgressOutbox } from '@/api/readerProgress'
import type { ReaderProgressSession } from '@/lib/readerProgress'

export type ProgressStatus = 'idle' | 'loading' | 'ready' | 'error'
export type ProgressIssue = 'conflict' | 'denied' | 'unavailable' | 'storage' | 'paused'

export interface DivinaProgress {
  status: ProgressStatus
  /** Server/local snapshot page to restore; undefined when no usable state exists. */
  restorePage?: number
  issue?: ProgressIssue
  /** Increments for every setup attempt so the page owner can re-apply restoration. */
  setupId: number
  reportPage: (page: number) => void
  primePage: (page: number) => void
  flush: () => Promise<void>
}

const FLUSH_DEBOUNCE_MS = 50

export function useDivinaProgress(bookId: string, userId: string | undefined, incognito: boolean): DivinaProgress {
  const [status, setStatus] = useState<ProgressStatus>('idle')
  const [restorePage, setRestorePage] = useState<number | undefined>(undefined)
  const [issue, setIssue] = useState<ProgressIssue | undefined>(undefined)
  const [setupId, setSetupId] = useState(0)

  const sessionRef = useRef<ReaderProgressSession | null>(null)
  const lastPageRef = useRef<number | null>(null)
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
    lastPageRef.current = null
    setStatus('loading')
    setSetupId(value => value + 1)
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
        const progress = prepared.state.progress
        setRestorePage(progress && !progress.completed ? progress.page : undefined)
        setStatus('ready')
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
        setRestorePage(undefined)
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

  const reportPage = useCallback((page: number) => {
    if (incognito || !sessionRef.current || page < 1) return
    if (lastPageRef.current === page) return
    lastPageRef.current = page
    const operationId = readerProgressOutbox.capture(sessionRef.current, 'comic', {
      page,
      modified: new Date().toISOString(),
    })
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

  const primePage = useCallback((page: number) => {
    lastPageRef.current = page
  }, [])

  const flush = useCallback(async () => {
    clearTimer()
    if (incognito) return
    await readerProgressOutbox.flush(bookId)
  }, [bookId, incognito])

  return useMemo(
    () => ({ status, restorePage, issue, setupId, reportPage, primePage, flush }),
    [status, restorePage, issue, setupId, reportPage, primePage, flush],
  )
}
