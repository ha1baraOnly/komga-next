import { useCallback, useRef, type Ref, type RefObject } from 'react'

const MAX_FOCUS_HISTORY = 8
const focusHistory: HTMLElement[] = []
let trackingInstalled = false

function recordFocusTarget(target: EventTarget | null) {
  if (!(target instanceof HTMLElement) || target === document.body || target === document.documentElement) return
  if (target.closest('[role="menu"]')) return
  const existingIndex = focusHistory.indexOf(target)
  if (existingIndex !== -1) focusHistory.splice(existingIndex, 1)
  focusHistory.push(target)
  if (focusHistory.length > MAX_FOCUS_HISTORY) {
    focusHistory.splice(0, focusHistory.length - MAX_FOCUS_HISTORY)
  }
}

export function ensureOverlayFocusTracking() {
  if (trackingInstalled || typeof document === 'undefined') return
  trackingInstalled = true
  document.addEventListener(
    'focusin',
    (event) => {
      recordFocusTarget(event.target)
    },
    true,
  )
  document.addEventListener(
    'pointerdown',
    (event) => {
      const target = event.target instanceof Element ? event.target : null
      recordFocusTarget(target?.closest('button, a[href], input, select, textarea, [role="button"], [tabindex]') ?? null)
    },
    true,
  )
}

export function getPreviousFocusOutside(container: HTMLElement | null): HTMLElement | null {
  if (typeof document === 'undefined') return null
  for (let index = focusHistory.length - 1; index >= 0; index -= 1) {
    const candidate = focusHistory[index]
    if (candidate.isConnected && (!container || !container.contains(candidate))) {
      return candidate
    }
  }
  const active = document.activeElement
  if (
    active instanceof HTMLElement &&
    active !== document.body &&
    active !== document.documentElement &&
    !active.closest('[role="menu"]') &&
    (!container || !container.contains(active))
  ) {
    return active
  }
  return null
}

export function useOverlayFocus(forwardedRef?: Ref<HTMLDivElement>) {
  const targets = useRef(new WeakMap<HTMLElement, HTMLElement | null>())
  const contentRef = useCallback((content: HTMLDivElement | null) => {
    if (content) {
      ensureOverlayFocusTracking()
      targets.current.set(content, getPreviousFocusOutside(content))
    }
    if (typeof forwardedRef === 'function') return forwardedRef(content)
    if (forwardedRef) forwardedRef.current = content
  }, [forwardedRef])

  const restoreFocus = useCallback((event: Event) => {
    const content = event.currentTarget as HTMLElement
    const target = targets.current.get(content)
    targets.current.delete(content)
    if (!event.defaultPrevented && target?.isConnected) {
      event.preventDefault()
      requestAnimationFrame(() => {
        if (!target.isConnected) return
        // A loading dialog may close while its replacement is already open.
        const openDialogs = document.querySelectorAll<HTMLElement>('[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]')
        const currentDialog = openDialogs.item(openDialogs.length - 1)
        if (!currentDialog || currentDialog.contains(target)) target.focus()
      })
    }
  }, [])

  return { contentRef, restoreFocus }
}

export function useMenuOverlayHandoff(triggerRef: RefObject<HTMLElement | null>) {
  const pending = useRef<(() => void) | null>(null)

  const openAfterMenuClose = (open: () => void) => {
    pending.current = open
  }
  const onCloseAutoFocus = (event: Event) => {
    const open = pending.current
    pending.current = null
    if (!open) return
    event.preventDefault()
    triggerRef.current?.focus()
    open()
  }

  return { openAfterMenuClose, onCloseAutoFocus }
}

ensureOverlayFocusTracking()
