import { execFile, execFileSync } from 'node:child_process'
import { createHash, randomUUID } from 'node:crypto'
import { mkdir, readFile, rm, stat, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { expect, request, type FullConfig } from '@playwright/test'

import type { BookDto, HistoricalEventDto, LibraryDto, Page, UserDto } from '../src/api/types'
import { expectedHistoryEntities } from './perf-baseline'

const run = promisify(execFile)
export const perfEmail = 'frontend-perf@example.test'
export const perfLibrary = 'Frontend Perf Library'
export interface PerfSeed {
  library: LibraryDto
  paged: BookDto
  webtoon: BookDto
  epub: BookDto
  seriesId: string
  history: HistoricalEventDto[]
  root: string
  password: string
  manifestHash: string
  totalBooks: number
}

export default async function seed({ projects }: FullConfig) {
  const output = process.env.KOMGA_PERF_OUTPUT!
  const root = process.env.KOMGA_PERF_FIXTURES!
  await mkdir(output, { recursive: true })
  await run('python3', [fileURLToPath(new URL('./make-perf-fixtures.py', import.meta.url)), root])
  const manifestRaw = await readFile(join(root, 'fixture-manifest.json'))
  const manifest = JSON.parse(manifestRaw.toString()) as {
    schemaVersion: number
    books: { path: string; bytes: number }[]
    totalBytes: number
  }
  if (manifest.schemaVersion !== 1) throw new Error('Unknown profiling fixture directory')
  // These two paths are created only by the separate scanner workload.
  await rm(join(root, 'Perf Scan Series'), { force: true, recursive: true })
  await rm(join(root, 'sse-manifest.json'), { force: true })
  for (const book of manifest.books) expect((await stat(join(root, book.path))).size).toBe(book.bytes)

  const api = await request.newContext({ baseURL: projects[0].use.baseURL })
  const password = randomUUID()
  try {
    const claim = await api.get('/api/v1/claim')
    await expect(claim).toBeOK()
    expect(await claim.json()).toEqual({ isClaimed: false })
    await expect(await api.post('/api/v1/claim', { data: { email: perfEmail, password } })).toBeOK()
    const libraryResponse = await api.post('/api/v1/libraries', { data: { name: perfLibrary, root } })
    await expect(libraryResponse).toBeOK()
    const library = await libraryResponse.json() as LibraryDto
    await expect(await api.post(`/api/v1/libraries/${library.id}/scan`)).toBeOK()

    let books: BookDto[] = []
    const allBooks = async () => {
      const response = await api.post('/api/v1/books/list?unpaged=true&sort=name,asc', {
        data: { condition: { libraryId: { operator: 'is', value: library.id } } },
      })
      await expect(response).toBeOK()
      const result = await response.json() as Page<BookDto>
      books = result.content
      return books
    }
    await expect.poll(async () => {
      const found = await allBooks()
      return { total: found.length, ready: found.filter((book) => book.media.status === 'READY').length }
    }, { timeout: 300_000, intervals: [500, 1000, 2000], message: 'Analyze the complete real profiling library' })
      .toEqual({ total: manifest.books.length, ready: manifest.books.length })

    // READY can precede the final metadata task write. Drain it before applying
    // deterministic metadata, otherwise a late scanner write can overwrite it.
    const idle = async () => {
      await expect.poll(async () => {
        const tasks = await api.get('/api/v1/tasks')
        await expect(tasks).toBeOK()
        return (await tasks.json()).count
      }, { timeout: 120_000, intervals: [500, 1000], message: 'Wait for idle scanner/task pool' }).toBe(0)
    }
    await idle()
    await allBooks()

    const find = (name: string) => {
      const book = books.find((item) => item.name === name)
      if (!book) throw new Error('Missing fixture book: ' + name)
      return book
    }
    const paged = find('Perf Paged Book')
    const webtoon = find('Perf Webtoon Book')
    const epub = find('Perf EPUB Book')
    expect(paged.media.pagesCount).toBe(120)
    expect(webtoon.media.pagesCount).toBe(160)
    expect(epub.media.mediaProfile).toBe('EPUB')
    expect(epub.media.epubDivinaCompatible).toBe(false)
    const volume = find('Perf Volume 001')
    await expect(await api.patch(`/api/v1/series/${paged.seriesId}/metadata`, {
      data: { readingDirection: 'LEFT_TO_RIGHT', readingDirectionLock: true },
    })).toBeOK()
    await expect(await api.patch(`/api/v1/series/${webtoon.seriesId}/metadata`, {
      data: { readingDirection: 'WEBTOON', readingDirectionLock: true },
    })).toBeOK()

    const releaseDateDate = new Date()
    // Use local noon so the serialized UTC date cannot roll over at midnight in the server timezone.
    releaseDateDate.setHours(12, 0, 0, 0)
    const releaseDate = releaseDateDate.toISOString()
    await expect(await api.patch('/api/v1/books/metadata', {
      data: { bookIds: books.map((book) => book.id), metadata: { releaseDate, releaseDateLock: true } },
    })).toBeOK()
    await allBooks()
    expect([...new Set(books.map((book) => book.metadata.releaseDate?.slice(0, 10)))]).toEqual([releaseDate.slice(0, 10)])
    const firstBooks = books.filter((book) => /^Perf Issue \d{3}-01$/.test(book.name))
    expect(firstBooks).toHaveLength(100)
    const me = await (await api.get('/api/v2/users/me')).json() as UserDto
    for (const [index, book] of firstBooks.slice(0, 40).entries()) {
      const state = await (await api.get(`/api/v1/books/${book.id}/read-progress/state`)).json()
      await expect(await api.patch(`/api/v1/books/${book.id}/read-progress`, {
        data: {
          page: index < 20 ? 3 : 2, completed: index < 20,
          modified: new Date().toISOString(), baseRevision: state.revision,
          operationId: randomUUID(), readerUserId: me.id,
        },
      })).toBeOK()
    }

    await idle()
    await allBooks()
    expect([...new Set(books.map((book) => book.metadata.releaseDate?.slice(0, 10)))]).toEqual([releaseDate.slice(0, 10)])

    const runtime = JSON.parse(await readFile(process.env.KOMGA_E2E_RUNTIME_INFO!, 'utf8')) as { container: string }
    const label = execFileSync('docker', ['inspect', '--format', '{{index .Config.Labels "com.komga-next.e2e"}}', runtime.container], { encoding: 'utf8' }).trim()
    if (label !== 'true') throw new Error('Refusing to seed History outside the isolated E2E database')
    const rows = firstBooks.map((book, index) => ({
      id: 'frontend-perf-history-' + String(index + 1).padStart(3, '0'),
      book_id: book.id, series_id: book.seriesId, n: index + 1,
    }))
    execFileSync('docker', ['exec', '-i', runtime.container, 'psql', '-U', 'komga', '-d', 'komga_e2e',
      '-v', 'ON_ERROR_STOP=1', '-v', 'history_rows=' + JSON.stringify(rows), '-v', 'series_id=' + firstBooks[0].seriesId], {
      encoding: 'utf8',
      input: `
INSERT INTO historical_event(id,type,book_id,series_id,properties,"timestamp")
SELECT id,'BookImported',book_id,series_id,convert_to('{}','UTF8'),
       CURRENT_TIMESTAMP + (100-n) * INTERVAL '1 millisecond'
FROM jsonb_to_recordset(:'history_rows'::jsonb) AS row(id text,book_id text,series_id text,n int);
INSERT INTO historical_event(id,type,book_id,series_id,properties,"timestamp") VALUES
('perf-edge-missing','BookImported','perf-missing-book','perf-missing-series',convert_to('{}','UTF8'),CURRENT_TIMESTAMP-INTERVAL '1 day'),
('perf-edge-series','SeriesAdded',NULL,:'series_id',convert_to('{}','UTF8'),CURRENT_TIMESTAMP-INTERVAL '2 days'),
('perf-edge-global','DuplicatePageDeleted',NULL,NULL,convert_to('{}','UTF8'),CURRENT_TIMESTAMP-INTERVAL '3 days'),
('perf-edge-partial','BookImported','perf-missing-book',:'series_id',convert_to('{}','UTF8'),CURRENT_TIMESTAMP-INTERVAL '4 days');
`,
    })
    const historyResponse = await api.get('/api/v1/history?page=0&size=100&sort=timestamp,desc')
    await expect(historyResponse).toBeOK()
    const history = (await historyResponse.json() as Page<HistoricalEventDto>).content
    expect(history).toHaveLength(100)
    expect(new Set(history.map((event) => event.bookId)).size).toBe(100)
    expect(new Set(history.map((event) => event.seriesId)).size).toBe(100)
    if (expectedHistoryEntities === 0) {
      expect(history.every((event) => event.bookTitle && event.seriesTitle)).toBe(true)
    }
    const fonts = await api.get('/api/v1/fonts/families')
    await expect(fonts).toBeOK()
    expect(await fonts.json()).toEqual(expect.arrayContaining([expect.objectContaining({ family: 'Perf Sans' })]))

    const seed: PerfSeed = {
      library, paged, webtoon, epub, seriesId: volume.seriesId, history, root, password,
      manifestHash: createHash('sha256').update(manifestRaw).digest('hex'), totalBooks: books.length,
    }
    await api.storageState({ path: join(output, 'auth.json') })
    await writeFile(join(output, 'seed.json'), JSON.stringify(seed, null, 2) + '\n')
    await writeFile(join(output, 'fixture-manifest.json'), manifestRaw)
    console.log(`Production fixture ready: ${books.length} books, ${manifest.totalBytes} archive bytes; scanner idle.`)
  } finally {
    await api.dispose()
  }
}
