import { expect, test } from '@playwright/test'

import { smokeEmail } from './seed'

test('production assets negotiate compression and revalidate on deep routes', async ({ request }) => {
  const html = await request.get('/admin/history', { headers: { 'Accept-Encoding': 'br' } })
  expect(html.status()).toBe(200)
  expect(html.headers()['content-encoding']).toBe('br')
  expect(html.headers()['cache-control']).toBe('no-cache')
  const entry = (await html.text()).match(/src="\.\/(assets\/[^"]+\.js)"/)?.[1]
  expect(entry).toBeTruthy()

  const compressed = await request.get('/admin/' + entry, { headers: { 'Accept-Encoding': 'gzip' } })
  expect(compressed.status()).toBe(200)
  expect(compressed.headers()['content-encoding']).toBe('gzip')
  expect(compressed.headers()['cache-control']).toContain('immutable')
  expect(compressed.headers()['vary']).toContain('Accept-Encoding')
  expect(compressed.headers()['content-type']).toMatch(/javascript/)
  const tag = compressed.headers().etag
  const unchanged = await request.get('/' + entry, {
    headers: { 'Accept-Encoding': 'gzip', 'If-None-Match': tag },
  })
  expect(unchanged.status()).toBe(304)
  expect((await unchanged.body()).length).toBe(0)
  const identity = await request.get('/' + entry, { headers: { 'Accept-Encoding': 'identity' } })
  expect(identity.headers()['content-encoding']).toBeUndefined()
  expect(identity.headers().etag).not.toBe(tag)
  const missing = await request.get('/admin/assets/missing-deadbeef.js')
  expect(missing.status()).toBe(404)
})

test('dialogs load on demand and a missing chunk has manual recovery', async ({ page }) => {
  const password = process.env.KOMGA_E2E_SMOKE_PASSWORD
  if (!password) throw new Error('Missing isolated smoke credentials')
  const login = await page.request.get('/api/v2/users/me', {
    headers: { Authorization: 'Basic ' + Buffer.from(smokeEmail + ':' + password).toString('base64') },
  })
  await expect(login).toBeOK()
  const scripts: string[] = []
  page.on('request', (request) => {
    if (request.resourceType() === 'script') scripts.push(request.url())
  })
  await page.goto('/')
  const add = page.getByRole('button', { name: 'Add library', exact: true })
  await expect(add).toBeVisible()
  expect(scripts.some((url) => /LibraryEditDialog-|schemas-|index\.esm-|EpubReader-/.test(url))).toBe(false)

  // Simulate an old tab requesting a removed deployment asset, not an API mock.
  await page.route('**/LibraryEditDialog-*.js', (route) => route.fulfill({ status: 404, body: 'Not Found' }))
  await add.click()
  await expect(page.getByRole('heading', { name: 'Could not load this page' })).toBeVisible()
  await page.unroute('**/LibraryEditDialog-*.js')
  await page.getByRole('button', { name: 'Reload page', exact: true }).click()
  await expect(add).toBeVisible()
  await add.click()
  const dialog = page.getByRole('dialog').filter({ has: page.getByRole('textbox', { name: 'Name', exact: true }) })
  await expect(dialog).toBeVisible()
  expect(scripts.some((url) => /LibraryEditDialog-/.test(url))).toBe(true)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
})
