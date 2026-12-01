import { useEffect, useRef } from 'react'

import { useMe } from '@/api/authHooks'
import { readerProgressOutbox } from '@/api/readerProgress'

/**
 * Binds the shared progress outbox to the verified account and keeps durable
 * work moving across online/pagehide events. The outbox itself is a module
 * singleton so a reader remount never loses an in-flight queue.
 */
export function useReaderProgressAuth(): void {
  const { data: user } = useMe()
  const userId = user?.id
  const previous = useRef<string | undefined>(undefined)

  useEffect(() => {
    if (userId) {
      readerProgressOutbox.confirm(userId)
    } else if (previous.current) {
      readerProgressOutbox.suspend(true)
    }
    previous.current = userId
  }, [userId])

  useEffect(() => {
    const resume = () => { void readerProgressOutbox.flush() }
    const hide = () => readerProgressOutbox.flushKeepalive()
    const visibility = () => {
      if (document.visibilityState === 'hidden') hide()
      else resume()
    }
    const authentication = (event: StorageEvent) => {
      if (event.key !== readerProgressOutbox.authKey && event.key !== null) return
      readerProgressOutbox.suspend()
    }
    window.addEventListener('online', resume)
    window.addEventListener('pageshow', resume)
    window.addEventListener('pagehide', hide)
    window.addEventListener('storage', authentication)
    document.addEventListener('visibilitychange', visibility)
    return () => {
      window.removeEventListener('online', resume)
      window.removeEventListener('pageshow', resume)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('storage', authentication)
      document.removeEventListener('visibilitychange', visibility)
    }
  }, [])
}
