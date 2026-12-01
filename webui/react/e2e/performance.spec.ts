import { execFile, execFileSync } from 'node:child_process'
import { copyFile, readFile, rm, writeFile } from 'node:fs/promises'
import { cpus, loadavg, totalmem } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { expect, test, type Locator, type Page, type Response } from '@playwright/test'

import { assertNoFailedAssets, conditions, contextFor, instrument, type NetworkRecorder, processMemory, snapshot, twoFrames, viewport, visiblePosters } from './perf-measure'
import type { PerfSeed } from './perf-seed'
import { allowMissingBaselineFont, compatibility, expectedHistoryEntities, revision, variant } from './perf-baseline'

const output = process.env.KOMGA_PERF_OUTPUT!
const samples = Number(process.env.KOMGA_PERF_SAMPLES ?? 5)
if (!Number.isInteger(samples) || samples < 1) throw new Error('KOMGA_PERF_SAMPLES must be a positive integer')
const run = promisify(execFile)
let seed: PerfSeed
type RouteKind = 'dashboard' | 'grid' | 'search' | 'paged' | 'webtoon' | 'epub' | 'history'
const save = (name: string, value: unknown) => writeFile(join(output, name + '.json'), JSON.stringify(value, null, 2) + '\n')

test.beforeAll(async () => { seed = JSON.parse(await readFile(join(output, 'seed.json'), 'utf8')) as PerfSeed })

function historyRequests(network: NetworkRecorder) {
  const entities = new Set(seed.history.flatMap((event) => [
    '/api/v1/books/' + event.bookId, '/api/v1/series/' + event.seriesId,
  ]))
  return {
    list: network.records.filter((entry) => new URL(entry.url).pathname === '/api/v1/history').length,
    entities: network.records.filter((entry) => entry.method === 'GET' && entities.has(new URL(entry.url).pathname)).length,
  }
}

function historyTable(page: Page) {
  return page.getByRole('table').filter({ has: page.getByRole('columnheader', { name: 'Type', exact: true }) })
}

async function epubPosition(page: Page) {
  try {
    return await page.frameLocator('#iframe-wrapper iframe').first().locator('body').evaluate((body) => {
      if (location.href === 'about:blank' || (body.textContent?.length ?? 0) < 100) return null
      return JSON.stringify([location.href, scrollX, scrollY, document.scrollingElement?.scrollLeft, body.getBoundingClientRect().x])
    })
  } catch { return null }
}

async function fontState(page: Page) {
  return page.frameLocator('#iframe-wrapper iframe').first().locator('body').evaluate(() => ({
    requested: 'Perf Sans',
    loaded: [...document.fonts].some((font) => font.family.replaceAll('"', '') === 'Perf Sans' && font.status === 'loaded'),
    registered: [...document.fonts].map((font) => ({ family: font.family, status: font.status })),
    computedBodyFamily: getComputedStyle(document.body).fontFamily,
  }))
}

async function settleRequests(network: NetworkRecorder) {
  await expect.poll(() => network.records.filter((entry) => !entry.completed && entry.kind !== 'EventSource').length,
    { timeout: 60_000, intervals: [100, 200, 500], message: 'Drain preceding finite requests before an independent action' },
  ).toBe(0)
}

async function ready(page: Page, kind: RouteKind, cardCount = 100) {
  if (kind === 'paged' || kind === 'webtoon') {
    await expect(page.getByRole('img', { name: 'Page 1', exact: true }))
      .toHaveJSProperty('naturalWidth', kind === 'paged' ? 1600 : 1000)
    await page.getByRole('img', { name: 'Page 1', exact: true }).evaluate((image: HTMLImageElement) => image.decode())
    if (kind === 'webtoon') await expect(page.locator('[data-page]')).toHaveCount(160)
  } else if (kind === 'epub') {
    const frame = page.frameLocator('#iframe-wrapper iframe').first()
    await expect(frame.getByRole('heading', { name: 'Perf chapter 1', exact: true })).toBeVisible()
    await frame.locator('body').evaluate(async () => { await document.fonts.ready })
    if (!allowMissingBaselineFont) await expect.poll(async () => (await fontState(page)).loaded).toBe(true)
  } else if (kind === 'history') {
    await expect(historyTable(page).getByRole('row')).toHaveCount(101)
    await expect(historyTable(page).getByRole('link')).toHaveCount(200)
  } else {
    const cards = page.locator('main .media-card-poster')
    if (kind === 'grid') await expect(cards).toHaveCount(cardCount)
    else await expect.poll(() => cards.count()).toBeGreaterThanOrEqual(kind === 'search' ? 40 : 100)
    await expect(page.locator('main [role="progressbar"]:not([aria-valuenow])')).toHaveCount(0)
    await visiblePosters(page)
  }
  await twoFrames(page)
}

async function renderedBooksMatch(page: Page, response: Response) {
  expect(response.ok()).toBe(true)
  const body = await response.json() as { content: { id: string }[] }
  await expect.poll(() => page.locator('main .media-card-poster img').evaluateAll((images) =>
    images.map((image) => new URL((image as HTMLImageElement).src).pathname.match(/\/books\/([^/]+)\/thumbnail/)?.[1]),
  ), { intervals: [16, 32, 50] }).toEqual(body.content.map((book) => book.id))
  await visiblePosters(page)
}

test('cold and warm navigation through production Go delivery', async ({ browser, baseURL }) => {
  const routes: { name: string; path: string; kind: RouteKind; cardCount?: number }[] = [
    { name: 'dashboard', path: '/', kind: 'dashboard' },
    { name: 'libraries-default', path: '/libraries/all', kind: 'grid', cardCount: 20 },
    { name: 'books-default', path: '/libraries/all/books', kind: 'grid', cardCount: 20 },
    { name: 'series-default', path: '/series/' + seed.seriesId, kind: 'grid', cardCount: 20 },
    { name: 'libraries', path: '/libraries/all?pageSize=100', kind: 'grid' },
    { name: 'books', path: '/libraries/all/books?pageSize=100', kind: 'grid' },
    { name: 'series', path: '/series/' + seed.seriesId + '?pageSize=100', kind: 'grid' },
    { name: 'search', path: '/search?q=Perf', kind: 'search' },
    { name: 'paged', path: '/read/' + seed.paged.id, kind: 'paged' },
    { name: 'webtoon', path: '/read/' + seed.webtoon.id, kind: 'webtoon' },
    { name: 'epub', path: '/read-epub/' + seed.epub.id, kind: 'epub' },
    { name: 'history', path: '/admin/history', kind: 'history' },
  ]
  const results: unknown[] = []
  const report = {
    workloadVersion: 2, scenarios: routes,
    variant, samples, conditions, viewport, browser: browser.version(), allowMissingBaselineFont,
    revision, compatibility,
    dirty: execFileSync('git', ['status', '--porcelain'], { encoding: 'utf8' }).trim() !== '',
    host: { cpu: cpus()[0]?.model, logicalCpus: cpus().length, totalMemoryBytes: totalmem(), loadAtStart: loadavg() },
    fixture: { books: seed.totalBooks, sha256: seed.manifestHash },
    notes: [
      'One untimed warmup per route primes server files; cold/warm refer to browser HTTP cache.',
      'Cold is a fresh authenticated context. Warm reloads in the same context after about:blank, clearing JS/Query state.',
      'CPU rate and network emulation are identical between revisions; these are local controlled samples, not field Web Vitals.',
      'CLS is the maximum session window excluding recent-input shifts, observed only until semantic readiness.',
      'LCP is the last candidate observed at readiness, not final lifecycle LCP. Transfer uses CDP received bytes; SSE remains open.',
      'An explicitly allowed missing baseline EPUB font is recorded and excludes EPUB timings from like-for-like performance claims.',
    ],
    results,
  }
  for (const route of routes) {
    for (let sample = -1; sample < samples; sample++) {
      const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
      const page = await context.newPage()
      const errors: string[] = []
      page.on('pageerror', (error) => errors.push(error.message))
      const { session, network } = await instrument(page)
      try {
        for (const cache of sample < 0 ? ['warmup'] : ['cold', 'warm']) {
          if (cache === 'warm') await page.goto('about:blank')
          network.reset()
          await page.goto(route.path, { waitUntil: 'domcontentloaded' })
          await ready(page, route.kind, route.cardCount)
          const measured = await snapshot(page, session, network)
          await assertNoFailedAssets(page, network)
          expect(errors).toEqual([])
          let history
          if (route.kind === 'history') {
            history = historyRequests(network)
            expect(history).toEqual({ list: 1, entities: expectedHistoryEntities })
          }
          if (sample >= 0) {
            results.push({ route: route.name, path: route.path, sample: sample + 1, cache, history,
              font: route.kind === 'epub' ? await fontState(page) : undefined, ...measured })
            await save('navigation', report)
            console.log(`${variant} ${route.name} ${sample + 1}/${samples} ${cache}: ${Math.round(measured.readyMs)} ms`)
          }
        }
      } catch (cause) {
        // Preserve server diagnostics before the owned runtime is removed.
        try {
          const runtime = JSON.parse(await readFile(join(output, 'runtime.json'), 'utf8')) as { runtime: string }
          await copyFile(join(runtime.runtime, 'komga.log'), join(output, 'navigation-backend-failure.log'))
        } catch { /* Keep the original browser failure if diagnostics are unavailable. */ }
        await save('navigation-failure', {
          route: route.name, sample, reason: String(cause), errors, network: network.snapshot(),
          images: await page.locator('main .media-card-poster img').evaluateAll((images) => images.map((node) => {
            const image = node as HTMLImageElement
            const rect = image.getBoundingClientRect()
            return { src: image.src, complete: image.complete, naturalWidth: image.naturalWidth,
              connected: image.isConnected, rect: rect.toJSON() }
          })),
        })
        await page.screenshot({ path: join(output, 'navigation-failure.png') })
        throw cause
      } finally { await context.close() }
    }
  }
  await save('navigation', { ...report, loadAtEnd: loadavg() })
})

test('history keeps links and missing-entity fallbacks', async ({ browser, baseURL }) => {
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { network } = await instrument(page)
  try {
    await page.goto('/admin/history')
    await ready(page, 'history')
    expect(historyRequests(network)).toEqual({ list: 1, entities: expectedHistoryEntities })
    const first = seed.history[0]
    const bookLink = historyTable(page).locator('a[href="/books/' + first.bookId + '"]')
    await expect(bookLink).toBeVisible()
    await bookLink.click()
    await expect(page).toHaveURL(new RegExp('/books/' + first.bookId + '$'))
    await expect(page.getByRole('main').getByRole('heading', { level: 2 })).toBeVisible()
    await page.goto('/admin/history')
    await ready(page, 'history')
    await historyTable(page).locator('a[href="/series/' + first.seriesId + '"]').click()
    await expect(page).toHaveURL(new RegExp('/series/' + first.seriesId + '$'))
    await page.goto('/admin/history')
    await ready(page, 'history')
    await page.getByRole('button', { name: 'Go to page 2', exact: true }).click()
    const rows = historyTable(page).getByRole('row')
    await expect(rows).toHaveCount(5)
    await expect(rows.nth(1).getByRole('link')).toHaveCount(0)
    await expect(rows.nth(1).getByRole('cell').nth(1)).toHaveText('perf-missing-series')
    await expect(rows.nth(1).getByRole('cell').nth(2)).toHaveText('perf-missing-book')
    await expect(rows.nth(2).getByRole('link')).toHaveCount(1)
    await expect(rows.nth(2).getByRole('cell').nth(2)).toHaveText('—')
    await expect(rows.nth(3).getByRole('link')).toHaveCount(0)
    await expect(rows.nth(3).getByRole('cell').nth(1)).toHaveText('—')
    await expect(rows.nth(3).getByRole('cell').nth(2)).toHaveText('—')
    await expect(rows.nth(4).getByRole('link')).toHaveCount(1)
    await expect(rows.nth(4).getByRole('cell').nth(2)).toHaveText('perf-missing-book')
    await save('history-semantics', { variant, passed: true, cases: ['book link', 'series link', 'missing both', 'series only', 'no references', 'missing book with existing series'] })
  } finally { await context.close() }
})

async function extendShelf(scope: Locator, target: number) {
  await scope.scrollIntoViewIfNeeded()
  await visiblePosters(scope.page())
  while (await scope.locator('.media-card-poster').count() < target) {
    const before = await scope.locator('.media-card-poster').count()
    await scope.evaluate((root) => {
      const scroller = [...root.querySelectorAll<HTMLElement>('div')].find((node) =>
        getComputedStyle(node).overflowX === 'auto' && node.scrollWidth > node.clientWidth,
      )
      if (!scroller) throw new Error('Shelf scroll container not found')
      scroller.scrollLeft = scroller.scrollWidth
    })
    await expect.poll(() => scope.locator('.media-card-poster').count()).toBeGreaterThan(before)
    await visiblePosters(scope.page())
  }
}

test('100-card interactions and infinite shelves', async ({ browser, baseURL }) => {
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { session, network } = await instrument(page)
  const actions: unknown[] = []
  const measure = async (name: string, action: () => Promise<void>) => {
    await settleRequests(network)
    network.reset()
    const start = await page.evaluate(() => performance.now())
    await action()
    actions.push({ name, ...await snapshot(page, session, network, start) })
    await save('interactions', { variant, conditions, actions })
  }
  try {
    await page.goto('/libraries/all/books?pageSize=100')
    await ready(page, 'grid')
    const toggles = page.getByRole('main').getByRole('button', { name: 'Toggle selection', exact: true })
    for (let attempt = 0; attempt < 3; attempt++) {
      await measure('select-one', async () => {
        await toggles.first().hover()
        await toggles.first().click()
        await expect(toggles.first()).toHaveAttribute('aria-pressed', 'true')
      })
      await measure('select-all-100', async () => {
        await page.getByRole('button', { name: 'Select all', exact: true }).click()
        await expect(page.locator('main button[aria-label="Toggle selection"][aria-pressed="true"]')).toHaveCount(100)
      })
      await measure('clear-selection', async () => {
        await page.getByRole('button', { name: 'Deselect all', exact: true }).click()
        await expect(page.locator('main button[aria-label="Toggle selection"][aria-pressed="true"]')).toHaveCount(0)
      })
    }
    await measure('sort-by-date-added', async () => {
      await page.getByRole('button', { name: 'Filter and sort', exact: true }).click()
      await page.getByRole('combobox').click()
      const [response] = await Promise.all([
        page.waitForResponse((response) => {
          const url = new URL(response.url())
          return url.pathname === '/api/v1/books/list' && url.searchParams.getAll('sort').includes('createdDate,desc')
        }),
        page.getByRole('option', { name: 'Date added', exact: true }).click(),
      ])
      await page.keyboard.press('Escape')
      await renderedBooksMatch(page, response)
    })
    await measure('filter-read-100-to-20', async () => {
      await page.getByRole('button', { name: 'Filter and sort', exact: true }).click()
      await page.getByRole('button', { name: 'Read status', exact: true }).click()
      const [response] = await Promise.all([
        page.waitForResponse((response) => new URL(response.url()).pathname === '/api/v1/books/list' &&
          (response.request().postData() ?? '').includes('"readStatus":{"operator":"is","value":"READ"}')),
        page.getByRole('button', { name: 'Read', exact: true }).click(),
      ])
      await page.keyboard.press('Escape')
      await renderedBooksMatch(page, response)
      await expect(page.locator('main .media-card-poster')).toHaveCount(20)
    })

    await page.goto('/')
    await ready(page, 'dashboard')
    await measure('dashboard-shelf-20-to-100', async () => {
      const shelf = page.getByRole('heading', { name: 'Recently Added Books', exact: true }).locator('..')
      await extendShelf(shelf, 100)
      await expect(shelf.locator('.media-card-poster')).toHaveCount(100)
    })
    await page.goto('/search?q=Perf')
    await ready(page, 'search')
    await measure('search-shelves-20-to-100', async () => {
      for (const name of ['Series', 'Books']) {
        const shelf = page.getByRole('heading', { name, exact: true }).locator('..')
        await extendShelf(shelf, 100)
        await expect(shelf.locator('.media-card-poster')).toHaveCount(100)
      }
    })
    await assertNoFailedAssets(page, network)
  } finally { await context.close() }
})

test('reader actions, frame intervals, progress outbox and memory checkpoints', async ({ browser, baseURL }) => {
  const results: unknown[] = []
  for (const kind of ['paged', 'webtoon', 'epub'] as const) {
    const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
    const page = await context.newPage()
    const { session, network } = await instrument(page)
    const book = seed[kind]
    const path = (kind === 'epub' ? '/read-epub/' : '/read/') + book.id
    try {
      await page.goto(path)
      await ready(page, kind)
      if (kind === 'epub' && allowMissingBaselineFont && !(await fontState(page)).loaded) {
        results.push({ kind, conditions, font: await fontState(page), blocked: true,
          reason: 'Known baseline Readium CSS MIME defect; font and page layout are not comparable.',
          readiness: await snapshot(page, session, network) })
        await save('readers', { variant, results })
        continue
      }
      const startState = await (await page.request.get('/api/v1/books/' + book.id + '/read-progress/state')).json()
      const checkpoints: unknown[] = [{ action: 0, ...await snapshot(page, session, network), processes: await processMemory(browser) }]
      const latencies: number[] = []
      let frames: number[] = []
      let epubStart: unknown
      if (kind === 'epub') {
        epubStart = await page.frameLocator('#iframe-wrapper iframe').first().locator('body').evaluate(() => ({
          href: location.href, x: document.scrollingElement?.scrollLeft, y: document.scrollingElement?.scrollTop,
        }))
      }
      await settleRequests(network)
      network.reset()
      const intervalStart = await page.evaluate(() => performance.now())
      if (kind === 'webtoon') {
        await page.mouse.move(viewport.width / 2, viewport.height / 2)
        const capture = page.evaluate(() => new Promise<number[]>((resolve) => {
          const values: number[] = []
          const begin = performance.now()
          let previous = begin
          const step = (now: number) => {
            values.push(now - previous)
            previous = now
            if (now - begin < 2000) requestAnimationFrame(step)
            else resolve(values)
          }
          requestAnimationFrame(step)
        }))
        for (let step = 0; step < 15; step++) {
          await page.mouse.wheel(0, 720)
          await page.waitForTimeout(100)
        }
        frames = await capture
      }
      for (let action = 1; action <= 30; action++) {
        const before = await page.evaluate(() => performance.now())
        if (kind === 'paged') {
          await page.keyboard.press('ArrowRight')
          const image = page.getByRole('img', { name: 'Page ' + (action + 1), exact: true })
          await expect(image).toHaveJSProperty('naturalWidth', 1600)
          await image.evaluate((node: HTMLImageElement) => node.decode())
        } else if (kind === 'webtoon') {
          const target = Math.min(160, 1 + Math.round(action * 159 / 30))
          const image = page.getByRole('img', { name: 'Page ' + target, exact: true })
          await image.scrollIntoViewIfNeeded()
          await expect(image).toHaveJSProperty('naturalWidth', 1000)
          await image.evaluate((node: HTMLImageElement) => node.decode())
        } else {
          const previous = await epubPosition(page)
          await page.getByRole('button', { name: 'Forward', exact: true }).last().click()
          await expect.poll(async () => {
            const next = await epubPosition(page)
            return next !== null && next !== previous
          }, { intervals: [16, 32, 50] }).toBe(true)
          await page.frameLocator('#iframe-wrapper iframe').first().locator('body').evaluate(async () => { await document.fonts.ready })
        }
        await twoFrames(page)
        latencies.push(await page.evaluate(() => performance.now()) - before)
        if (action % 10 === 0) checkpoints.push({
          action, ...await snapshot(page, session, network, intervalStart), processes: await processMemory(browser),
        })
      }
      let epubEnd: unknown
      if (kind === 'epub') {
        epubEnd = await page.frameLocator('#iframe-wrapper iframe').first().locator('body').evaluate(() => ({
          href: location.href, x: document.scrollingElement?.scrollLeft, y: document.scrollingElement?.scrollTop,
        }))
        expect(epubEnd).not.toEqual(epubStart)
      }
      // Allow the reader's 500 ms location debounce to enqueue its final operation.
      await page.waitForTimeout(650)
      const writes = () => network.records.filter((entry) =>
        new URL(entry.url).pathname === '/api/v1/books/' + book.id + (kind === 'epub' ? '/progression' : '/read-progress') &&
        entry.method === (kind === 'epub' ? 'PUT' : 'PATCH'))
      await expect.poll(async () => {
        const pending = await page.evaluate((bookId) => Object.keys(localStorage).filter((key) => {
          if (!key.includes('reader-progress.v1:') || !key.includes(':operation:')) return false
          try { return JSON.parse(localStorage.getItem(key) ?? '{}').bookId === bookId } catch { return false }
        }).length, book.id)
        return pending === 0 && writes().length > 0 && writes().every((entry) => entry.completed && entry.status === 200 && !entry.failure)
      }, { timeout: 20_000, intervals: [100, 200, 500] }).toBe(true)
      const finalState = await (await page.request.get('/api/v1/books/' + book.id + '/read-progress/state')).json()
      expect(finalState.revision).not.toBe(startState.revision)
      if (kind !== 'epub') expect(finalState.progress?.page).toBe(kind === 'paged' ? 31 : 160)
      const progress = writes()
      results.push({
        kind, conditions, font: kind === 'epub' ? await fontState(page) : undefined,
        actions: 30, actionToReadyMs: latencies, webtoonFrameIntervalsMs: frames,
        progressWrites: progress, finalState, checkpoints, epubStart, epubEnd,
        end: await snapshot(page, session, network, intervalStart),
        notes: ['Action-to-ready includes automation and two animation frames; it is not INP.',
          'Webtoon seeks cover the entire 160-page book, separately from the continuous wheel sample.',
          'RSS is reported per process and may include shared pages; JS heap excludes decoded-image/GPU memory.'],
      })
      await save('readers', { variant, results })
      await assertNoFailedAssets(page, network)
    } finally { await context.close() }
  }
})

test('real scanner SSE burst while a dashboard shelf is expanded', async ({ browser, baseURL }) => {
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { session, network } = await instrument(page)
  try {
    await page.goto('/')
    await ready(page, 'dashboard')
    const shelf = page.getByRole('heading', { name: 'Recently Added Books', exact: true }).locator('..')
    await extendShelf(shelf, 100)
    const before = await shelf.locator('.media-card-poster').count()
    await run('python3', [fileURLToPath(new URL('./make-perf-fixtures.py', import.meta.url)), seed.root, '--append', '10'])
    await settleRequests(network)
    network.reset()
    const start = await page.evaluate(() => performance.now())
    await expect(await page.request.post('/api/v1/libraries/' + seed.library.id + '/scan')).toBeOK()
    await expect.poll(async () => {
      const response = await page.request.post('/api/v1/books/list?unpaged=true', {
        data: { condition: { libraryId: { operator: 'is', value: seed.library.id } } },
      })
      return (await response.json()).content.filter((book: { media: { status: string } }) => book.media.status === 'READY').length
    }, { timeout: 120_000, intervals: [500, 1000] }).toBe(seed.totalBooks + 10)
    await expect.poll(async () => {
      const tasks = await page.request.get('/api/v1/tasks')
      await expect(tasks).toBeOK()
      return (await tasks.json()).count
    }, { timeout: 120_000, intervals: [500, 1000] }).toBe(0)
    const idleObservedMs = await page.evaluate(() => performance.now()) - start
    await expect.poll(() => network.sse.length).toBeGreaterThan(0)
    // Keep a fixed observation tail after all new books are READY and the task pool is idle.
    await page.waitForTimeout(5000)
    await save('sse', {
      variant, conditions, idleObservedMs, observationTailMs: 5000, addedBooks: 10, shelfBefore: before, shelfAfter: await shelf.locator('.media-card-poster').count(),
      ...await snapshot(page, session, network, start),
    })
    await assertNoFailedAssets(page, network)
  } finally {
    await context.close()
    await rm(join(seed.root, 'Perf Scan Series'), { force: true, recursive: true })
    await rm(join(seed.root, 'sse-manifest.json'), { force: true })
  }
})

test('dashboard first reveal stays stable with empty reading shelves', async ({ browser, baseURL }) => {
  test.skip(process.env.KOMGA_PERF_EMPTY_SHELVES !== '1', 'Opt-in empty-section layout check in the isolated fixture')
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { session, network } = await instrument(page)
  try {
    const list = async () => {
      const response = await page.request.post('/api/v1/books/list?unpaged=true', {
        data: { condition: { libraryId: { operator: 'is', value: seed.library.id } } },
      })
      await expect(response).toBeOK()
      return (await response.json()).content as { id: string; readProgress?: unknown }[]
    }
    for (const book of (await list()).filter((book) => book.readProgress)) {
      await expect(await page.request.delete('/api/v1/books/' + book.id + '/read-progress')).toBeOK()
    }
    expect((await list()).some((book) => book.readProgress)).toBe(false)
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Recently Added Books', exact: true })).toBeVisible()
    await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0)
    await expect(page.getByRole('heading', { name: 'Keep Reading', exact: true })).toHaveCount(0)
    await expect(page.getByRole('heading', { name: 'On Deck', exact: true })).toHaveCount(0)
    await visiblePosters(page)
    await settleRequests(network)
    expect((await snapshot(page, session, network)).cls).toBeLessThan(0.05)
    await assertNoFailedAssets(page, network)
  } finally { await context.close() }
})


test('session preparation overlaps route code and preserves logout protection', async ({ browser, baseURL }) => {
  test.skip(variant === 'baseline', 'Early session preparation is a candidate contract; historical baseline navigation is measured separately.')
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { network } = await instrument(page)
  let release!: () => void
  const held = new Promise<void>((resolve) => { release = resolve })
  let routeHeld = false
  await page.route('**/BrowseBooks-*.js', async (route) => {
    routeHeld = true
    await held
    await route.continue()
  })
  try {
    const navigation = page.goto('/libraries/all/books', { waitUntil: 'domcontentloaded' })
    try {
      await expect.poll(() => routeHeld).toBe(true)
      await expect.poll(() => network.records.filter((record) =>
        new URL(record.url).pathname === '/api/v2/users/me' && record.completed && record.status === 200,
      ).length).toBe(1)
      // Real session restoration must complete while the real route module is held.
      expect(network.records.some((record) => new URL(record.url).pathname === '/api/v1/books/list')).toBe(false)
    } finally { release() }
    await navigation
    await ready(page, 'grid', 20)
    for (const path of ['/api/v2/users/me', '/api/v1/libraries', '/api/v1/client-settings/user/list']) {
      expect(network.records.filter((record) => new URL(record.url).pathname === path)).toHaveLength(1)
    }
    await page.getByRole('button', { name: 'My Account', exact: true }).click()
    await page.getByRole('button', { name: 'Sign out', exact: true }).click()
    await expect(page).toHaveURL(/\/login/)
    await expect(page.locator('.media-card-poster')).toHaveCount(0)
    network.reset()
    await page.goto('/libraries/all/books?pageSize=20&search=private')
    await expect(page).toHaveURL(/\/login\?redirect=/)
    expect(new URL(page.url()).searchParams.get('redirect')).toBe('/libraries/all/books?pageSize=20&search=private')
    expect(network.records.some((record) => new URL(record.url).pathname === '/api/v1/books/list')).toBe(false)
  } finally { release(); await context.close() }
})

test('card actions retain focus, dialogs and mutations after first activation', async ({ browser, baseURL }) => {
  test.skip(variant === 'baseline', 'The candidate fixes the old overlapping read/action controls; baseline timing does not assert that fix.')
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  try {
    for (const path of ['/libraries/all/books', '/libraries/all']) {
      await page.setViewportSize(viewport)
      await page.goto(path)
      if (path === '/libraries/all') await page.getByRole('tab', { name: 'Series', exact: true }).click()
      await ready(page, 'grid', 20)
      const action = page.getByRole('main').getByRole('button', { name: 'Actions', exact: true }).first()
      await action.click()
      await expect(page.getByRole('menu')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toBeHidden()
      await expect(action).toBeFocused()
      await expect(page.locator('[role="dialog"], [role="alertdialog"], [role="menu"]')).toHaveCount(0)
      await action.press('Enter')
      const addAction = path.endsWith('/books') ? 'Add to read list' : 'Add to collection'
      await page.getByRole('menuitem', { name: addAction, exact: true }).click()
      const addDialog = page.getByRole('dialog')
      const addInput = addDialog.getByRole('textbox')
      await expect(addInput).toBeFocused()
      await page.keyboard.type('Focus check')
      await expect(addInput).toHaveValue('Focus check')
      await page.keyboard.press('Escape')
      await expect(addDialog).toBeHidden()
      await expect(action).toBeFocused()
      await action.press('Enter')
      await page.getByRole('menuitem', { name: 'Delete', exact: true }).click()
      await expect(page.getByRole('dialog')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('dialog')).toBeHidden()
      await expect(page.locator('[role="dialog"], [role="alertdialog"], [role="menu"]')).toHaveCount(0)
      await action.press('Enter')
      await expect(page.getByRole('menu')).toBeVisible()
      const markRead = page.getByRole('menuitem', { name: 'Mark as read', exact: true })
      const markUnread = page.getByRole('menuitem', { name: 'Mark as unread', exact: true })
      const next = await markRead.count() ? markRead : markUnread
      const [mutation] = await Promise.all([
        page.waitForResponse((response) => response.request().method() !== 'GET' && /\/read-progress/.test(response.url())),
        next.click(),
      ])
      expect(mutation.ok()).toBe(true)
      await expect(page.getByRole('menu')).toBeHidden()
      await expect(page.locator('main .media-card-poster')).toHaveCount(20)
      expect(new URL(page.url()).pathname).toBe(path)
      if (path === '/libraries/all/books') {
        // Keep details, reading and actions independently reachable on narrow cards.
        await page.setViewportSize({ width: 440, height: 900 })
        await action.click()
        await expect(page.getByRole('menu')).toBeVisible()
        await page.keyboard.press('Escape')
        await expect(page.locator('[role="dialog"], [role="alertdialog"], [role="menu"]')).toHaveCount(0)
        await expect(action).toBeFocused()
        await page.getByRole('main').getByRole('button')
          .filter({ has: page.locator('.media-card-poster') }).first().locator('.media-card-title').click()
        await expect(page).toHaveURL(/\/books\/[^/?]+$/)
        const bookId = new URL(page.url()).pathname.split('/').at(-1)
        await page.goBack()
        await ready(page, 'grid', 20)
        await page.getByRole('main').getByRole('link', { name: 'Read', exact: true }).first().click()
        await expect(page).toHaveURL(/\/read(?:-epub)?\/[^/?]+/)
        const readingPath = new URL(page.url()).pathname
        expect(readingPath.split('/').at(-1)).toBe(bookId)
        if (readingPath.startsWith('/read-epub/')) await ready(page, 'epub')
        else await expect(page.locator('[data-active-spread="true"] img').first()).toBeVisible()
      }
    }
  } finally { await context.close() }
})


test('reader initial images precede offscreen prefetch across navigation and spreads', async ({ browser, baseURL }) => {
  test.skip(variant === 'baseline', 'Visible-first scheduling is a candidate contract; the baseline keeps its original prefetch policy.')
  for (const scenario of ['single-jump', 'cover', 'double', 'failure', 'webtoon-restore', 'webtoon-unknown-restore', 'webtoon-visible-pair'] as const) {
    const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
    await context.addInitScript((scenario) => {
      const key = 'komga-react:reader'
      const value = JSON.parse(localStorage.getItem(key)!)
      value.state.pageLayout = scenario === 'double' ? 'double-no-cover' : scenario === 'cover' ? 'double' : 'single'
      value.state.readingDirection = scenario.startsWith('webtoon') ? 'WEBTOON' : 'LEFT_TO_RIGHT'
      localStorage.setItem(key, JSON.stringify(value))
    }, scenario)
    const page = await context.newPage()
    if (scenario === 'webtoon-visible-pair') await page.setViewportSize({ width: 450, height: 2400 })
    const book = scenario.startsWith('webtoon') ? seed.webtoon : seed.paged
    const target = scenario.endsWith('restore') ? 40 : 1
    const required = scenario === 'double' || scenario === 'webtoon-visible-pair' ? [1, 2] : [target]
    const hold = scenario === 'single-jump' ? [1, 2] : required
    const gates = new Map(hold.map((number) => {
      let release!: () => void
      const promise = new Promise<void>((resolve) => { release = resolve })
      return [number, { promise, release }] as const
    }))
    if (scenario === 'webtoon-unknown-restore') {
      // Real images and server responses, with the supported missing-dimensions
      // metadata case. This is a correctness fixture, never a timing sample.
      await page.route('**/api/v1/books/' + book.id + '/pages', async (route) => {
        const response = await route.fetch()
        const pages = await response.json() as { width?: number; height?: number }[]
        await route.fulfill({ response, json: pages.map((item) => ({ ...item, width: undefined, height: undefined })) })
      })
    }
    const requested: number[] = []
    const pattern = new RegExp('/api/v1/books/' + book.id + '/pages/(\\d+)(?:\\?.*)?$')
    await page.route(pattern, async (route) => {
      const number = Number(new URL(route.request().url()).pathname.match(/\/pages\/(\d+)$/)?.[1])
      requested.push(number)
      await gates.get(number)?.promise
      if (scenario === 'failure' && number === 1) await route.abort('failed')
      else await route.continue()
    })
    try {
      await page.goto('/read/' + book.id + '?page=' + target, { waitUntil: 'domcontentloaded' })
      await expect.poll(() => [...requested].sort((a, b) => a - b)).toEqual(required)
      await twoFrames(page)
      expect([...requested].sort((a, b) => a - b)).toEqual(required)
      if (scenario === 'single-jump') {
        await page.keyboard.press('ArrowRight')
        await expect.poll(() => requested.includes(2)).toBe(true)
        gates.get(1)!.release()
        await expect(page.locator('img[alt="Page 1"]')).toHaveJSProperty('naturalWidth', 1600)
        await twoFrames(page)
        // A late completion for page one cannot release prefetch while page two is pending.
        expect(requested.every((number) => number <= 2)).toBe(true)
      } else if (required.length === 2) {
        gates.get(1)!.release()
        await expect(page.getByRole('img', { name: 'Page 1', exact: true })).toHaveJSProperty('naturalWidth', book === seed.webtoon ? 1000 : 1600)
        await twoFrames(page)
        expect(requested.every((number) => required.includes(number))).toBe(true)
      }
      for (const gate of gates.values()) gate.release()
      if (scenario === 'failure') {
        await expect.poll(() => requested.some((number) => number !== 1)).toBe(true)
        await page.keyboard.press('ArrowRight')
      }
      const finalPage = scenario === 'single-jump' || scenario === 'failure' ? 2 : target
      await expect(page.getByRole('img', { name: 'Page ' + finalPage, exact: true })).toHaveJSProperty('naturalWidth', book === seed.webtoon ? 1000 : 1600)
      await expect.poll(() => requested.some((number) => !hold.includes(number))).toBe(true)
      if (scenario.endsWith('restore')) {
        const rect = await page.getByRole('img', { name: 'Page 40', exact: true }).boundingBox()
        expect(Math.abs(rect!.y)).toBeLessThan(4)
      }
    } finally {
      for (const gate of gates.values()) gate.release()
      await page.unrouteAll({ behavior: 'wait' })
      await context.close()
    }
  }
})


test('page images revalidate across fresh reader documents', async ({ browser, baseURL }) => {
  const results: unknown[] = []
  const report = {
    workloadVersion: 1, variant, revision, samples, conditions, viewport, browser: browser.version(),
    dirty: execFileSync('git', ['status', '--porcelain'], { encoding: 'utf8' }).trim() !== '',
    host: { cpu: cpus()[0]?.model, logicalCpus: cpus().length, totalMemoryBytes: totalmem(), loadAtStart: loadavg() },
    fixture: { books: seed.totalBooks, sha256: seed.manifestHash }, results,
    notes: [
      'Same production frontend and deterministic fixture; cold/warm describe the browser HTTP cache.',
      'Warm navigates via about:blank, with new document and Query state. The current image must revalidate.',
      'Wire status is CDP responseReceivedExtraInfo; Chromium may expose the reused body as normalized status 200.',
      'Candidate requires private validation, wire 304 and zero image body transfer. Historical baseline only records this contract.',
      'One untimed warmup per reader primes server files. Incomplete offscreen requests are recorded separately.',
      'This focused workload covers two reader entry routes, not the full navigation/action/SSE workload.',
    ],
  }
  for (const [kind, book] of [['paged', seed.paged], ['webtoon', seed.webtoon]] as const) {
    const imagePath = '/api/v1/books/' + book.id + '/pages/1'
    for (let sample = -1; sample < samples; sample++) {
      const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
      const page = await context.newPage()
      const { session, network } = await instrument(page)
      const errors: string[] = []
      page.on('pageerror', (error) => errors.push(error.message))
      let firstTag: string | undefined
      try {
        for (const cache of sample < 0 ? ['warmup'] : ['cold', 'warm']) {
          if (cache === 'warm') await page.goto('about:blank')
          network.reset()
          await page.goto('/read/' + book.id, { waitUntil: 'domcontentloaded' })
          await ready(page, kind)
          const measured = await snapshot(page, session, network)
          await assertNoFailedAssets(page, network)
          expect(errors).toEqual([])
          const current = network.records.filter((entry) => new URL(entry.url).pathname === imagePath)
          expect(current).toHaveLength(1)
          const image = { ...current[0] }
          expect(image.completed).toBe(true)
          if (cache !== 'warm') {
            expect(image.wireStatus).toBe(200)
            firstTag = image.etag
          }
          if (variant !== 'baseline') {
            expect(image.cacheControl).toBe('private, no-cache')
            expect(image.etag).toMatch(/^W\/"[a-f0-9]+"$/)
            if (cache === 'warm') {
              expect(image.etag).toBe(firstTag)
              expect(image.wireStatus).toBe(304)
              expect(image.receivedBodyBytes).toBe(0)
              expect(image.transferBytes).toBeLessThan(16 * 1024)
            }
          }
          if (sample >= 0) {
            results.push({ route: kind, cache, sample: sample + 1, currentImage: image, ...measured })
            await save('page-cache', report)
            console.log(`${variant} cache ${kind} ${sample + 1}/${samples} ${cache}: ${Math.round(measured.readyMs)} ms, wire ${image.wireStatus}, image ${image.transferBytes} B`)
          }
        }
        if (variant !== 'baseline' && sample === 0) {
          const denied = await page.evaluate(async (path) => {
            const response = await fetch(path, { credentials: 'omit', cache: 'no-cache' })
            return { status: response.status, etag: response.headers.get('etag') }
          }, imagePath)
          expect(denied).toEqual({ status: 401, etag: null })
        }
      } finally {
        await context.close()
      }
    }
  }
})

test('selection mode interactions across 100-card browse routes', async ({ browser, baseURL }) => {
  const context = await contextFor(browser, baseURL!, join(output, 'auth.json'))
  const page = await context.newPage()
  const { session, network } = await instrument(page)
  const actions: unknown[] = []
  const report = {
    variant,
    revision,
    conditions,
    viewport,
    browser: browser.version(),
    host: { cpu: cpus()[0]?.model, logicalCpus: cpus().length, totalMemoryBytes: totalmem(), loadAtStart: loadavg() },
    routes: [
      { name: 'browse-libraries-series', path: '/libraries/all?pageSize=100' },
      { name: 'browse-books', path: '/libraries/all/books?pageSize=100' },
      { name: 'browse-series-books', path: `/series/${seed.seriesId}?pageSize=100` },
    ],
    actions,
  }
  const measure = async (route: string, name: string, action: () => Promise<void>) => {
    await settleRequests(network)
    network.reset()
    const start = await page.evaluate(() => performance.now())
    await action()
    actions.push({ route, name, ...await snapshot(page, session, network, start) })
    await save('selection-interactions', report)
  }
  try {
    for (const route of report.routes) {
      await page.goto(route.path, { waitUntil: 'domcontentloaded' })
      await ready(page, 'grid', 100)
      const toggles = page.getByRole('main').getByRole('button', { name: 'Toggle selection', exact: true })
      for (let attempt = 0; attempt < 3; attempt++) {
        await measure(route.name, 'enter-selection-mode', async () => {
          await page.getByRole('button', { name: 'Select', exact: true }).click()
          await expect(page.getByRole('button', { name: 'Deselect all', exact: true })).toBeVisible()
          await expect(page.locator('main button[aria-label="Toggle selection"][aria-pressed="true"]')).toHaveCount(0)
        })
        await measure(route.name, 'select-one-in-mode', async () => {
          await toggles.first().click()
          await expect(toggles.first()).toHaveAttribute('aria-pressed', 'true')
          await expect(page.getByText('1 selected', { exact: true })).toBeVisible()
        })
        await measure(route.name, 'select-all-100', async () => {
          await page.getByRole('button', { name: 'Select all', exact: true }).click()
          await expect(page.locator('main button[aria-label="Toggle selection"][aria-pressed="true"]')).toHaveCount(100)
          await expect(page.getByText('100 selected', { exact: true })).toBeVisible()
        })
        await measure(route.name, 'clear-selection-and-exit-mode', async () => {
          await page.getByRole('button', { name: 'Deselect all', exact: true }).click()
          await expect(page.locator('main button[aria-label="Toggle selection"][aria-pressed="true"]')).toHaveCount(0)
          await expect(page.getByRole('button', { name: 'Select', exact: true })).toBeVisible()
        })
      }
    }
    await assertNoFailedAssets(page, network)
    await save('selection-interactions', { ...report, hostAtEnd: loadavg() })
  } finally { await context.close() }
})
