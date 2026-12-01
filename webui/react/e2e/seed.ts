import { execFile } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { expect, request, type FullConfig } from '@playwright/test'

import type { BookDto, LibraryDto, Page } from '../src/api/types'

export const smokeEmail = 'playwright@example.test'
export const smokeLibrary = 'Playwright Library'
export const smokeSeries = 'Playwright Series'
export const smokeBook = 'Playwright Issue 01'

const run = promisify(execFile)
const comicScript = fileURLToPath(new URL('./make-comic.py', import.meta.url))

export default async function seed({ projects }: FullConfig) {
  const api = await request.newContext({ baseURL: projects[0].use.baseURL })
  const root = await mkdtemp(join(tmpdir(), 'komga-e2e-comics-'))
  const clean = () => rm(root, { recursive: true, force: true })

  try {
    const series = join(root, smokeSeries)
    await mkdir(series)
    await run('python3', [comicScript, join(series, `${smokeBook}.cbz`)])

    const claim = await api.get('/api/v1/claim')
    await expect(claim).toBeOK()
    expect(await claim.json(), 'The smoke test needs a fresh backend').toEqual({ isClaimed: false })

    const password = randomUUID()
    await expect(await api.post('/api/v1/claim', { data: { email: smokeEmail, password } })).toBeOK()
    const response = await api.post('/api/v1/libraries', { data: { name: smokeLibrary, root } })
    await expect(response).toBeOK()
    const library = (await response.json()) as LibraryDto
    await expect(await api.post(`/api/v1/libraries/${library.id}/scan`)).toBeOK()

    await expect.poll(async () => {
      const books = await api.get('/api/v1/books')
      await expect(books).toBeOK()
      const { content } = (await books.json()) as Page<BookDto>
      const book = content.find((item) => item.name === smokeBook)
      return book?.media.status === 'READY' ? book.media.pagesCount : book?.media.status
    }, { message: 'Wait for the scan and analysis of the three-page comic', timeout: 45_000 }).toBe(3)

    process.env.KOMGA_E2E_SMOKE_PASSWORD = password
  } catch (error) {
    await clean()
    throw error
  } finally {
    await api.dispose()
  }

  return clean
}
