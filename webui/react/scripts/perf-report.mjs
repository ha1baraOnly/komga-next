import assert from 'node:assert/strict'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join, resolve } from 'node:path'

const args = process.argv.slice(2)
const navigationOnly = args.includes('--navigation-only')
const paths = args.filter((argument) => argument !== '--navigation-only')
assert(paths.length <= 2 && paths.every((path) => !path.startsWith('--')), 'Expected comparison root, output and optional --navigation-only')
const root = resolve(paths[0] ?? '../../temp/frontend-perf')
const destination = resolve(paths[1] ?? join(root, 'summary.json'))
const read = async (directory, name) => JSON.parse(await readFile(join(directory, name + '.json'), 'utf8'))
const median = (values) => {
  const sorted = [...values].sort((a, b) => a - b)
  const middle = Math.floor(sorted.length / 2)
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2
}
const stats = (values) => {
  assert(values.length > 0 && values.every(Number.isFinite), 'Expected finite measured values')
  return { n: values.length, median: median(values), min: Math.min(...values), max: Math.max(...values) }
}
const observedStats = (values) => {
  const measured = values.filter(Number.isFinite)
  return measured.length ? stats(measured) : null
}
const percentile = (values, fraction) => [...values].sort((a, b) => a - b)[Math.max(0, Math.ceil(values.length * fraction) - 1)]
const sumGroups = (row, field) => Object.values(row.network.groups).reduce((sum, group) => sum + (group[field] ?? 0), 0)
const grouped = (values, key) => {
  const result = new Map()
  for (const value of values) {
    const name = key(value)
    if (!result.has(name)) result.set(name, [])
    result.get(name).push(value)
  }
  return result
}

const knownBaselines = JSON.parse(await readFile(new URL('../e2e/perf-baselines.json', import.meta.url), 'utf8'))
const runs = {}
for (const profile of ['native', 'controlled']) {
  for (const variant of ['baseline', 'candidate']) {
    const name = variant + '-' + profile
    const directory = join(root, name)
    const navigation = await read(directory, 'navigation')
    assert.equal(navigation.variant, variant)
    assert.equal(navigation.conditions.profile, profile)
    const compatibility = variant === 'baseline' ? knownBaselines[navigation.revision] : undefined
    assert(!navigation.allowMissingBaselineFont || compatibility?.epubCssMimeDefect, 'Undocumented EPUB font exception')
    const expectedHistoryEntities = compatibility?.historyEntityRequests ?? 0
    const scenarioNames = ['dashboard', 'libraries', 'books', 'series', 'search', 'paged', 'webtoon', 'epub', 'history']
    if (navigation.workloadVersion === 2) scenarioNames.push('libraries-default', 'books-default', 'series-default')
    else assert(navigation.workloadVersion === undefined || navigation.workloadVersion === 1, 'Unknown navigation workload version')
    assert.deepEqual([...new Set(navigation.results.map((row) => row.route))].sort(), scenarioNames.sort(), 'Need the complete declared navigation workload')
    assert.equal(navigation.results.length, scenarioNames.length * 2 * navigation.samples, 'Need both cache states for every scenario')
    const routes = {}
    for (const [key, rows] of grouped(navigation.results, (row) => row.route + '/' + row.cache)) {
      assert.equal(rows.length, navigation.samples)
      const categories = [...new Set(rows.flatMap((row) => Object.keys(row.network.groups)))]
      routes[key] = {
        readyMs: stats(rows.map((row) => row.readyMs)),
        fcpMs: stats(rows.map((row) => row.fcpMs)),
        lcpAtReadyMs: observedStats(rows.map((row) => row.lcpAtReadyMs)),
        cls: stats(rows.map((row) => row.cls)),
        longTaskCount: stats(rows.map((row) => row.longTasks.count)),
        longTaskTotalMs: stats(rows.map((row) => row.longTasks.totalMs)),
        longTaskMaxMs: stats(rows.map((row) => row.longTasks.maxMs)),
        activeElements: stats(rows.map((row) => row.dom.elements)),
        httpRequests: stats(rows.map((row) => sumGroups(row, 'requests'))),
        completedTransferBytes: stats(rows.map((row) => sumGroups(row, 'transferBytes'))),
        incompleteBodyBytes: stats(rows.map((row) => sumGroups(row, 'incompleteBodyBytes'))),
        network: Object.fromEntries(categories.map((category) => [category, Object.fromEntries(
          ['requests', 'transferBytes', 'incompleteBodyBytes', 'canceled', 'cached', 'failed'].map((field) =>
            [field, stats(rows.map((row) => row.network.groups[category]?.[field] ?? 0))]),
        )])),
        encodings: Object.fromEntries(categories.map((category) => [category,
          [...new Set(rows.flatMap((row) => Object.keys(row.network.groups[category]?.encodings ?? {})))],
        ])),
        font: rows[0].font,
        fontLoadedEverySample: rows[0].font ? rows.every((row) => row.font.loaded) : undefined,
        history: rows[0].history,
        requestStartsMs: Object.fromEntries(Object.entries({
          me: (path) => /\/api\/v2\/users\/me$/.test(path),
          libraries: (path) => /\/api\/v1\/libraries$/.test(path),
          userSettings: (path) => /\/client-settings\/user\/list$/.test(path),
          list: (path) => /\/(books\/list|series\/list|books\/ondeck|series\/new|series\/updated|history|search)$/.test(path),
          poster: (path) => /\/thumbnail(?:\/|$)/.test(path),
          pageImage: (path, record) => /\/books\/[^/]+\/pages\/\d+/.test(path) && record.kind === 'Image',
        }).map(([name, matches]) => [name, observedStats(rows.map((row) => {
          const starts = row.network.requests.filter((record) => matches(new URL(record.url).pathname, record)).map((record) =>
            (record.startedAtSeconds - row.metrics.NavigationStart) * 1000)
          return starts.length ? Math.min(...starts) : undefined
        }))])),
      }
      if (rows[0].history) {
        for (const row of rows) assert.deepEqual(row.history, { list: 1, entities: expectedHistoryEntities })
      }
      if (!navigation.allowMissingBaselineFont && rows[0].font) assert(rows.every((row) => row.font.loaded))
    }
    assert.equal(Object.keys(routes).length, scenarioNames.length * 2)

    let extra = {}
    if (!navigationOnly) {
      const actions = (await read(directory, 'interactions')).actions
      const interactions = Object.fromEntries([...grouped(actions, (action) => action.name)].map(([key, rows]) => [key, {
        intervalMs: stats(rows.map((row) => row.intervalMs)),
        longTaskCount: stats(rows.map((row) => row.longTasks.count)),
        longTaskMaxMs: stats(rows.map((row) => row.longTasks.maxMs)),
        cls: stats(rows.map((row) => row.cls)),
        activeElements: stats(rows.map((row) => row.dom.elements)),
        issuedRequests: stats(rows.map((row) => sumGroups(row, 'requests'))),
      }]))
      const readers = {}
      for (const row of (await read(directory, 'readers')).results) {
        if (row.blocked) {
          assert(row.kind === 'epub' && navigation.allowMissingBaselineFont && compatibility?.epubCssMimeDefect, 'Unexpected blocked reader')
          readers[row.kind] = { blocked: true, reason: row.reason, font: row.font }
          continue
        }
        assert.equal(row.actions, 30)
        assert(row.progressWrites.length > 0 && row.progressWrites.every((entry) => entry.completed && entry.status === 200 && !entry.failure))
        readers[row.kind] = {
          actions: row.actions, actionToReadyMs: { ...stats(row.actionToReadyMs), p95: percentile(row.actionToReadyMs, 0.95) },
          wheelFrames: row.webtoonFrameIntervalsMs.length ? {
            ...stats(row.webtoonFrameIntervalsMs), p95: percentile(row.webtoonFrameIntervalsMs, 0.95),
            over33Ms: row.webtoonFrameIntervalsMs.filter((value) => value > 33.34).length,
          } : undefined,
          longTasks: row.end.longTasks, cls: row.end.cls, font: row.font,
          progressWrites: row.progressWrites.length, allWritesAcknowledged: true,
          finalPage: row.finalState.progress?.page,
          checkpoints: row.checkpoints.map((point) => ({
            action: point.action, heapMiB: point.metrics.JSHeapUsedSize / 1048576,
            dom: point.dom, rendererRssMiB: point.processes.filter((process) => process.type === 'renderer').map((process) =>
              process.rssKiB === null ? null : process.rssKiB / 1024),
          })),
        }
      }
      assert.deepEqual(Object.keys(readers).sort(), ['epub', 'paged', 'webtoon'])

      const rawSse = await read(directory, 'sse')
      const apiRequests = rawSse.network.requests.filter((entry) => new URL(entry.url).pathname.startsWith('/api/'))
      const sse = {
        addedBooks: rawSse.addedBooks, intervalMs: rawSse.intervalMs, idleObservedMs: rawSse.idleObservedMs,
        observationTailMs: rawSse.observationTailMs, shelfBefore: rawSse.shelfBefore, shelfAfter: rawSse.shelfAfter,
        messages: rawSse.network.sseMessages, apiRequests: apiRequests.length,
        listDataRequests: rawSse.network.groups.api?.requests ?? 0,
        posterRequests: rawSse.network.groups.posters?.requests ?? 0,
        apiByPath: Object.fromEntries([...grouped(apiRequests, (entry) => new URL(entry.url).pathname)]
          .map(([path, entries]) => [path, entries.length])),
        eventsByName: Object.fromEntries([...grouped(rawSse.network.sseEvents, (event) => event.name)]
          .map(([event, entries]) => [event, entries.length])),
        longTasks: rawSse.longTasks, cls: rawSse.cls,
      }
      const semantics = await read(directory, 'history-semantics')
      assert(semantics.passed)
      extra = { interactions, readers, sse, historySemantics: semantics.cases }
    }
    runs[name] = {
      revision: navigation.revision, dirty: navigation.dirty, compatibility, samples: navigation.samples,
      conditions: navigation.conditions, viewport: navigation.viewport, browser: navigation.browser,
      host: navigation.host, loadAtEnd: navigation.loadAtEnd, fixture: navigation.fixture,
      workloadVersion: navigation.workloadVersion ?? 1,
      notes: navigation.notes, routes, ...extra,
    }
  }
}
assert.equal(new Set(Object.values(runs).map((run) => run.fixture.sha256)).size, 1, 'Fixture manifests must match')
assert.equal(new Set(Object.values(runs).map((run) => run.workloadVersion)).size, 1, 'Navigation workloads must match')
assert.equal(new Set(Object.values(runs).map((run) => run.samples)).size, 1, 'All four runs need matching repetitions')
for (const variant of ['baseline', 'candidate']) {
  assert.equal(runs[variant + '-native'].revision, runs[variant + '-controlled'].revision, 'Compare the same revision across profiles')
  assert.equal(runs[variant + '-native'].samples, runs[variant + '-controlled'].samples, 'Use matching repetition counts')
}
await mkdir(dirname(destination), { recursive: true })
await writeFile(destination, JSON.stringify({
  schema: 2, comparison: navigationOnly ? 'navigation-only' : 'full',
  notes: [
    'Navigation samples are summarized with median and range, not population percentiles or significance claims.',
    'Completed CDP transfer includes headers; incomplete received body is a separate lower bound. Open SSE has no final byte total.',
    'A documented historical EPUB baseline CSS/font failure changes rendering; only those flagged baseline timings are diagnostic and excluded from like-for-like improvement claims.',
    'Interaction intervals include browser automation and two frames. Reader p95 describes these 30 scripted actions, not field INP.',
    'RSS is per renderer process and includes browser-managed image memory; timing runs never force GC.',
  ],
  runs,
}, null, 2) + '\n')
console.log('Wrote ' + destination)
