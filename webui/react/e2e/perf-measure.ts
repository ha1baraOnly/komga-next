import { readFile } from 'node:fs/promises'

import { expect, type Browser, type BrowserContext, type CDPSession, type Page } from '@playwright/test'

type Timed = { startTime: number; duration: number }
type Shift = Timed & { value: number; hadRecentInput: boolean }
type EventTiming = Timed & { name: string; interactionId: number; processingStart: number; processingEnd: number }
interface Observations {
  longTasks: Timed[]
  shifts: Shift[]
  paints: { name: string; startTime: number }[]
  lcp: number[]
  events: EventTiming[]
}
declare global {
  interface Window { __frontendPerf: Observations }
}

const native = process.env.KOMGA_PERF_PROFILE === 'native'
export const conditions = {
  profile: native ? 'native' : 'controlled',
  cpuRate: native ? 1 : Number(process.env.KOMGA_PERF_CPU_RATE ?? 4),
  networkEmulation: !native,
  latencyMs: native ? 0 : 40,
  downloadBytesPerSecond: native ? -1 : 1_250_000,
  uploadBytesPerSecond: native ? -1 : 1_250_000,
}
if (!Number.isFinite(conditions.cpuRate) || conditions.cpuRate < 1) throw new Error('CPU rate must be at least 1')
export const viewport = { width: 1365, height: 900 }

export async function contextFor(browser: Browser, baseURL: string, authPath: string): Promise<BrowserContext> {
  const state = JSON.parse(await readFile(authPath, 'utf8'))
  state.origins = [{
    origin: new URL(baseURL).origin,
    localStorage: [
      { name: 'komga-react:ui', value: JSON.stringify({ state: { locale: 'en', themeMode: 'light', pageSizes: { history: 100 } }, version: 1 }) },
      { name: 'komga-react:reader', value: JSON.stringify({ state: {
        readingDirection: 'LEFT_TO_RIGHT', pageLayout: 'single', pagedScale: 'screen',
        continuousScale: 'width', sidePadding: 0, pageMargin: 0, animations: true, alwaysFullscreen: false,
      }, version: 1 }) },
      { name: 'komga-react:epub-reader', value: JSON.stringify({ state: {
        appearance: 'readium-default-on', verticalScroll: false, columnCount: '1', direction: 'ltr',
        fontSize: 100, lineHeight: 1, pageMargins: 1, fontFamily: 'Perf Sans',
        navigationClick: true, navigationButtons: true,
      }, version: 1 }) },
    ],
  }]
  const context = await browser.newContext({
    baseURL, storageState: state, viewport, locale: 'en-US', colorScheme: 'light', reducedMotion: 'no-preference',
  })
  context.setDefaultTimeout(30_000)
  context.setDefaultNavigationTimeout(60_000)
  await context.addInitScript(() => {
    const data: Observations = { longTasks: [], shifts: [], paints: [], lcp: [], events: [] }
    window.__frontendPerf = data
    const observe = (type: string, callback: (entry: PerformanceEntry) => void) => {
      if (!PerformanceObserver.supportedEntryTypes.includes(type)) return
      new PerformanceObserver((list) => list.getEntries().forEach(callback))
        .observe({ type, buffered: true, durationThreshold: 16 } as PerformanceObserverInit)
    }
    observe('longtask', (entry) => data.longTasks.push({ startTime: entry.startTime, duration: entry.duration }))
    observe('layout-shift', (entry) => {
      const shift = entry as PerformanceEntry & { value: number; hadRecentInput: boolean }
      data.shifts.push({ startTime: shift.startTime, duration: shift.duration, value: shift.value, hadRecentInput: shift.hadRecentInput })
    })
    observe('paint', (entry) => data.paints.push({ name: entry.name, startTime: entry.startTime }))
    observe('largest-contentful-paint', (entry) => data.lcp.push(entry.startTime))
    observe('event', (entry) => {
      const timing = entry as PerformanceEventTiming & { interactionId: number }
      data.events.push({ name: timing.name, startTime: timing.startTime, duration: timing.duration,
        interactionId: timing.interactionId, processingStart: timing.processingStart, processingEnd: timing.processingEnd })
    })
  })
  return context
}

interface NetworkRecord {
  url: string
  method: string
  kind: string
  status?: number
  wireStatus?: number
  etag?: string
  startedAtSeconds: number
  finishedAtSeconds?: number
  encoding?: string
  mimeType?: string
  cacheControl?: string
  cached: boolean
  transferBytes: number
  completed: boolean
  receivedBodyBytes: number
  canceled?: boolean
  failure?: string
}

export class NetworkRecorder {
  readonly records: NetworkRecord[] = []
  readonly sse: { name: string; time: number }[] = []
  private byId = new Map<string, NetworkRecord>()
  private wireStatuses = new Map<string, number>()
  constructor(readonly session: CDPSession) {
    session.on('Network.requestWillBeSent', (event) => {
      const record: NetworkRecord = {
        url: event.request.url, method: event.request.method, kind: event.type ?? 'Other',
        wireStatus: this.wireStatuses.get(event.requestId),
        startedAtSeconds: event.timestamp,
        cached: false, transferBytes: 0, completed: false, receivedBodyBytes: 0,
      }
      this.byId.set(event.requestId, record)
      this.records.push(record)
    })
    // Chromium exposes a revalidated body as status 200 in responseReceived.
    // ExtraInfo retains the actual 304 returned on the wire.
    session.on('Network.responseReceivedExtraInfo', ({ requestId, statusCode }) => {
      this.wireStatuses.set(requestId, statusCode)
      const record = this.byId.get(requestId)
      if (record) {
        record.wireStatus = statusCode
        record.cached ||= statusCode === 304
      }
    })
    session.on('Network.requestServedFromCache', ({ requestId }) => {
      const record = this.byId.get(requestId)
      if (record) record.cached = true
    })
    session.on('Network.responseReceived', ({ requestId, response }) => {
      const record = this.byId.get(requestId)
      if (!record) return
      const headers = Object.fromEntries(Object.entries(response.headers).map(([key, value]) => [key.toLowerCase(), String(value)]))
      record.status = response.status
      record.etag = headers.etag
      record.encoding = headers['content-encoding'] ?? 'identity'
      record.mimeType = response.mimeType
      record.cacheControl = headers['cache-control']
      record.cached ||= Boolean(response.fromDiskCache || response.fromServiceWorker)
    })
    session.on('Network.dataReceived', ({ requestId, encodedDataLength }) => {
      const record = this.byId.get(requestId)
      if (record) record.receivedBodyBytes += encodedDataLength
    })
    session.on('Network.loadingFinished', ({ requestId, encodedDataLength, timestamp }) => {
      const record = this.byId.get(requestId)
      if (record) {
        record.finishedAtSeconds = timestamp
        record.transferBytes = encodedDataLength
        record.completed = true
      }
    })
    session.on('Network.loadingFailed', ({ requestId, errorText, canceled, timestamp }) => {
      const record = this.byId.get(requestId)
      if (record) {
        record.completed = true
        record.finishedAtSeconds = timestamp
        record.canceled = Boolean(canceled)
        if (!canceled) record.failure = errorText
      }
    })
    session.on('Network.eventSourceMessageReceived', (event) => this.sse.push({ name: event.eventName, time: event.timestamp }))
  }
  reset() { this.records.length = 0; this.sse.length = 0; this.byId.clear(); this.wireStatuses.clear() }
  snapshot() {
    const groups: Record<string, { requests: number; transferBytes: number; incompleteBodyBytes: number; canceled: number; cached: number; failed: number; encodings: Record<string, number> }> = {}
    for (const entry of this.records) {
      if (!entry.url.startsWith('http')) continue
      const path = new URL(entry.url).pathname
      const category = /\/thumbnail(?:\/|$)/.test(path) ? 'posters'
        : /\/fonts\//.test(path) || entry.kind === 'Font' ? 'fonts'
        : /\/books\/[^/]+\/(pages|resource|manifest|positions)/.test(path) ? 'reader'
        : path.startsWith('/api/') ? 'api'
        : entry.kind === 'Script' ? 'js'
        : entry.kind === 'Stylesheet' ? 'css'
        : entry.kind === 'Document' ? 'document'
        : path.startsWith('/sse/') ? 'sse' : 'other'
      const group = groups[category] ??= { requests: 0, transferBytes: 0, incompleteBodyBytes: 0, canceled: 0, cached: 0, failed: 0, encodings: {} }
      group.requests++
      group.transferBytes += entry.transferBytes
      if (!entry.completed || entry.canceled || entry.failure) group.incompleteBodyBytes += entry.receivedBodyBytes
      group.canceled += Number(Boolean(entry.canceled))
      group.cached += Number(entry.cached)
      group.failed += Number(Boolean(entry.failure) || (entry.status ?? 0) >= 400)
      if (entry.encoding) group.encodings[entry.encoding] = (group.encodings[entry.encoding] ?? 0) + 1
    }
    return {
      groups, sseMessages: this.sse.length, sseEvents: [...this.sse],
      incomplete: this.records.filter((entry) => (!entry.completed || entry.canceled || entry.failure) && entry.kind !== 'EventSource').map((entry) => ({ ...entry })),
      requests: this.records.map((entry) => ({ ...entry })),
    }
  }
}

export async function instrument(page: Page) {
  const session = await page.context().newCDPSession(page)
  await session.send('Network.enable')
  await session.send('Performance.enable')
  await session.send('Emulation.setCPUThrottlingRate', { rate: conditions.cpuRate })
  if (conditions.networkEmulation) {
    await session.send('Network.emulateNetworkConditions', {
      offline: false, latency: conditions.latencyMs, downloadThroughput: conditions.downloadBytesPerSecond,
      uploadThroughput: conditions.uploadBytesPerSecond, connectionType: 'wifi',
    })
  }
  return { session, network: new NetworkRecorder(session) }
}

export async function twoFrames(page: Page) {
  await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
}

export async function visiblePosters(page: Page) {
  await page.waitForFunction(() => [...document.querySelectorAll<HTMLImageElement>('main .media-card-poster img')]
    .filter((image) => {
      const rect = image.getBoundingClientRect()
      return rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth
    }).every((image) => image.complete && image.naturalWidth > 0))
  await page.evaluate(async () => {
    const visible = [...document.querySelectorAll<HTMLImageElement>('main .media-card-poster img')].filter((image) => {
      const rect = image.getBoundingClientRect()
      return rect.bottom > 0 && rect.right > 0 && rect.top < innerHeight && rect.left < innerWidth
    })
    await Promise.all(visible.map((image) => image.decode()))
  })
  await twoFrames(page)
}

export function cls(shifts: Shift[]) {
  let maximum = 0, sum = 0, start = Number.NEGATIVE_INFINITY, previous = Number.NEGATIVE_INFINITY
  for (const shift of shifts.filter((entry) => !entry.hadRecentInput)) {
    if (shift.startTime - previous > 1000 || shift.startTime - start > 5000) {
      sum = 0
      start = shift.startTime
    }
    sum += shift.value
    maximum = Math.max(maximum, sum)
    previous = shift.startTime
  }
  return maximum
}

export async function snapshot(page: Page, session: CDPSession, network: NetworkRecorder, since = 0) {
  await twoFrames(page)
  const observation = await page.evaluate(() => ({
    now: performance.now(),
    data: window.__frontendPerf,
    navigation: performance.getEntriesByType('navigation')[0]?.toJSON(),
    elements: document.querySelectorAll('*').length,
    images: document.querySelectorAll('img').length,
    loadedImages: [...document.images].filter((image) => image.complete && image.naturalWidth > 0).length,
  }))
  const tasks = observation.data.longTasks.filter((entry) => entry.startTime >= since)
  const shifts = observation.data.shifts.filter((entry) => entry.startTime >= since)
  const metrics = await session.send('Performance.getMetrics') as { metrics: { name: string; value: number }[] }
  const dom = await session.send('Memory.getDOMCounters') as { documents: number; nodes: number; jsEventListeners: number }
  return {
    readyMs: observation.now, intervalMs: observation.now - since,
    fcpMs: observation.data.paints.find((entry) => entry.name === 'first-contentful-paint')?.startTime,
    lcpAtReadyMs: observation.data.lcp.at(-1),
    longTasks: { count: tasks.length, totalMs: tasks.reduce((sum, entry) => sum + entry.duration, 0), maxMs: Math.max(0, ...tasks.map((entry) => entry.duration)) },
    cls: cls(shifts), rawLayoutShifts: shifts,
    eventTimings: observation.data.events.filter((entry) => entry.startTime >= since),
    dom: { ...dom, elements: observation.elements, images: observation.images, loadedImages: observation.loadedImages },
    metrics: Object.fromEntries(metrics.metrics.map((entry) => [entry.name, entry.value])),
    network: network.snapshot(),
    navigation: observation.navigation,
  }
}

export async function processMemory(browser: Browser) {
  const session = await browser.newBrowserCDPSession()
  try {
    const { processInfo } = await session.send('SystemInfo.getProcessInfo') as { processInfo: { id: number; type: string }[] }
    return await Promise.all(processInfo.filter((entry) => ['renderer', 'GPU', 'browser'].includes(entry.type)).map(async (entry) => {
      try {
        const status = await readFile(`/proc/${entry.id}/status`, 'utf8')
        return { ...entry, rssKiB: Number(status.match(/^VmRSS:\s+(\d+)/m)?.[1] ?? 0) }
      } catch { return { ...entry, rssKiB: null } }
    }))
  } finally { await session.detach() }
}

export async function assertNoFailedAssets(page: Page, network: NetworkRecorder) {
  expect(network.records.filter((entry) => ['Script', 'Stylesheet', 'Font'].includes(entry.kind) &&
    (entry.failure || (entry.status ?? 0) >= 400))).toEqual([])
  await expect(page.getByRole('heading', { name: 'Could not load this page' })).toHaveCount(0)
}
