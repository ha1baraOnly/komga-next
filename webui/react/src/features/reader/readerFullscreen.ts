type ReaderFullscreenDocument = Document & {
  webkitFullscreenElement?: Element | null
  webkitFullscreenEnabled?: boolean
  webkitExitFullscreen?: () => Promise<void> | void
}

type ReaderFullscreenElement = HTMLElement & {
  webkitRequestFullscreen?: () => Promise<void> | void
}

let pendingFullscreenRequest: Promise<void> | null = null

function fullscreenDocument(): ReaderFullscreenDocument {
  return document as ReaderFullscreenDocument
}

export function getReaderFullscreenElement(): Element | null {
  const doc = fullscreenDocument()
  return doc.fullscreenElement ?? doc.webkitFullscreenElement ?? null
}

export function readerFullscreenEnabled(): boolean {
  const doc = fullscreenDocument()
  return Boolean(doc.fullscreenEnabled ?? doc.webkitFullscreenEnabled)
}

async function performFullscreenRequest(): Promise<void> {
  const element = document.documentElement as ReaderFullscreenElement
  if (typeof element.requestFullscreen === 'function') {
    await element.requestFullscreen({ navigationUI: 'hide' })
    return
  }
  if (typeof element.webkitRequestFullscreen === 'function') {
    await element.webkitRequestFullscreen()
    return
  }
  throw new Error('Fullscreen API is unavailable')
}

export function requestReaderFullscreen(): Promise<void> {
  if (getReaderFullscreenElement()) return Promise.resolve()
  if (!pendingFullscreenRequest) {
    pendingFullscreenRequest = performFullscreenRequest().finally(() => {
      pendingFullscreenRequest = null
    })
  }
  return pendingFullscreenRequest
}

export async function exitReaderFullscreen(): Promise<void> {
  const doc = fullscreenDocument()
  if (typeof doc.exitFullscreen === 'function') {
    await doc.exitFullscreen()
    return
  }
  if (typeof doc.webkitExitFullscreen === 'function') {
    await doc.webkitExitFullscreen()
  }
}
