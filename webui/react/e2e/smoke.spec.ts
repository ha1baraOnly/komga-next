import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

import type { ReaderProgressStateDto } from '../src/lib/readerProgress'

import { smokeBook, smokeEmail, smokeLibrary, smokeSeries } from './seed'

async function expectAccessible(page: Page) {
  const { violations } = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .analyze()
  expect(violations.map(({ id, nodes }) => ({
    id,
    nodes: nodes.map(({ target, failureSummary }) => ({ target, failureSummary })),
  }))).toEqual([])
}

test('sign in, browse, open user management, and restore reading progress', async ({ page }) => {
  const password = process.env.KOMGA_E2E_SMOKE_PASSWORD
  if (!password) throw new Error('The Playwright setup did not seed the smoke account')

  const main = page.getByRole('main')
  const nav = page.getByRole('navigation', { name: 'Main navigation' })
  await test.step('Sign in through the real form', async () => {
    await page.goto('/login')
    await expect(page).toHaveTitle('Sign in - Komga')
    const signIn = page.getByRole('button', { name: 'Sign in', exact: true })
    await expect(signIn).toBeEnabled()
    await expectAccessible(page)
    await page.getByRole('textbox', { name: 'Email', exact: true }).fill(smokeEmail)
    await page.getByLabel('Password', { exact: true }).fill(password)
    await signIn.click()
    await expect(page).toHaveTitle('Home - Komga')
    await expect(nav).toBeVisible()
  })

  await test.step('Skip to content with the keyboard and open the library, series, and book', async () => {
    const skip = page.getByRole('link', { name: 'Skip to main content' })
    await expect(skip).toHaveCSS('clip-path', 'inset(50%)')
    await page.keyboard.press('Tab')
    await expect(skip).toBeFocused()
    await expect(skip).toHaveCSS('clip-path', 'none')
    await page.keyboard.press('Enter')
    await expect(main).toBeFocused()

    const library = nav.getByRole('link', { name: smokeLibrary, exact: true })
    await library.click()
    await expect(library).toHaveAttribute('aria-current', 'page')
    await expect(main).toBeFocused()
    await expect(page).toHaveTitle('Series - Komga')
    const series = main.getByRole('button', { name: smokeSeries })
    await expect(series).toBeVisible()
    await expectAccessible(page)
    await series.click()
    await expect(main.getByRole('heading', { name: smokeSeries, exact: true })).toBeVisible()
    await expect(page).toHaveTitle('Series details - Komga')
    await main.getByRole('button', { name: smokeBook }).getByText(smokeBook).click()
    await expect(main.getByRole('heading', { name: smokeBook, level: 2, exact: true })).toBeVisible()
    await expect(page).toHaveTitle('Book details - Komga')
  })
  const bookPath = new URL(page.url()).pathname

  await test.step('Open user management from the mobile drawer and switch the title language', async () => {
    const desktopViewport = page.viewportSize()!
    await page.setViewportSize({ width: 700, height: 850 })
    await expect(nav).toBeHidden()
    await page.getByRole('button', { name: 'Navigation menu' }).click()
    await nav.getByRole('link', { name: 'Users', exact: true }).click()
    await expect(nav).toBeHidden()
    await expect(main).toBeFocused()

    await page.setViewportSize(desktopViewport)
    // The fixed shell deliberately omits per-page heading blocks; the table is the page content.
    const userTable = main.getByRole('table').filter({ has: page.getByRole('columnheader', { name: 'Roles' }) })
    await expect(userTable).toBeVisible()
    await expect(userTable.getByRole('cell', { name: smokeEmail, exact: true })).toBeVisible()
    const addUser = main.getByRole('button', { name: 'Add User', exact: true })
    await addUser.click()
    const dialog = page.getByRole('dialog', { name: 'Add User' })
    await expect(dialog).toBeVisible()
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('textbox', { name: 'Email', exact: true })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(addUser).toBeFocused()

    await expect(page).toHaveTitle('Users - Komga')
    const toolbar = page.getByRole('banner')
    await toolbar.getByRole('button', { name: 'Language', exact: true }).click()
    await page.getByRole('menuitem', { name: '简体中文', exact: true }).click()
    await expect(page).toHaveTitle('用户 - Komga')
    await toolbar.getByRole('button', { name: '语言', exact: true }).click()
    await page.getByRole('menuitem', { name: 'English', exact: true }).click()
    await expect(page).toHaveTitle('Users - Komga')
  })

  await test.step('Turn to page two and restore it from the backend after a refresh', async () => {
    await page.goBack()
    await expect(page).toHaveURL(bookPath)
    await main.getByRole('button', { name: 'Read', exact: true }).click()
    await expect(page.getByRole('img', { name: 'Page 1', exact: true })).toHaveJSProperty('naturalWidth', 96)
    await page.getByRole('button', { name: 'Next page', exact: true }).click()
    const secondPage = page.getByRole('img', { name: 'Page 2', exact: true })
    await expect(secondPage).toHaveJSProperty('naturalWidth', 96)

    await expect.poll(async () => {
      const state = await page.request.get(`/api/v1${bookPath}/read-progress/state`)
      await expect(state).toBeOK()
      return ((await state.json()) as ReaderProgressStateDto).progress?.page
    }).toBe(2)

    await page.evaluate(() => localStorage.clear())
    await page.reload()
    await expect(secondPage).toHaveJSProperty('naturalWidth', 96)
    await page.getByRole('button', { name: 'Back to book', exact: true }).click()
    await expect(page).toHaveTitle('Book details - Komga')
  })

  await test.step('Keep newer cross-device progress through a conflict and accept the next deliberate turn', async () => {
    const progressPath = `/api/v1${bookPath}/read-progress`
    const statePath = `${progressPath}/state`
    const state = async () => {
      const response = await page.request.get(statePath)
      await expect(response).toBeOK()
      return await response.json() as ReaderProgressStateDto
    }
    const updateFromAnotherClient = async (number: number, completed: boolean) => {
      await expect(await page.request.patch(progressPath, {
        headers: { 'X-Requested-With': 'XMLHttpRequest' },
        data: { page: number, completed },
      })).toBeOK()
    }
    const firstPage = page.getByRole('img', { name: 'Page 1', exact: true })
    const nextPage = page.getByRole('button', { name: 'Next page', exact: true })
    await updateFromAnotherClient(1, false)
    const readerLoadedState = page.waitForResponse((response) =>
      new URL(response.url()).pathname === statePath && response.ok(),
    )
    await page.goto(`/read/${bookPath.split('/').at(-1)}?page=1`)
    await readerLoadedState
    await expect(firstPage).toHaveJSProperty('naturalWidth', 96)

    await updateFromAnotherClient(3, true)
    const remote = await state()
    expect(remote.progress).toMatchObject({ page: 3, completed: true })
    const [conflict] = await Promise.all([
      page.waitForResponse((response) =>
        new URL(response.url()).pathname === progressPath && response.request().method() === 'PATCH',
      ),
      nextPage.click(),
    ])
    expect(conflict.status()).toBe(409)
    await expect(firstPage).toHaveJSProperty('naturalWidth', 96)
    expect(await state()).toEqual(remote)

    const [write] = await Promise.all([
      page.waitForResponse((response) =>
        new URL(response.url()).pathname === progressPath && response.request().method() === 'PATCH',
      ),
      nextPage.click(),
    ])
    expect(write.status()).toBe(200)
    expect(write.request().postDataJSON()).toMatchObject({ page: 2, baseRevision: remote.revision })
    const after = await state()
    expect(after.revision).toBe(String(BigInt(remote.revision) + 1n))
    expect(after.progress).toMatchObject({ page: 2, completed: false })
  })
})
