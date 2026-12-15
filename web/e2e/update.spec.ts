import { expect, type Locator, type Page, test } from '@playwright/test'
import { expectAccessible, login } from './helpers'

async function box(locator: Locator) {
  const b = await locator.boundingBox()
  if (!b) throw new Error('not rendered')
  return b
}

async function expectApart(a: Locator, b: Locator) {
  const [p, q] = [await box(a), await box(b)]
  const overlap = p.x < q.x + q.width && q.x < p.x + p.width && p.y < q.y + q.height && q.y < p.y + p.height
  expect(overlap, 'boxes overlap').toBe(false)
}

async function announceNewVersion(page: Page) {
  // A worker only waits for the reload while it has a page to take over.
  await page.evaluate(() => navigator.serviceWorker.ready)
  await page.reload()
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)
  // A new script URL makes the browser install the worker again, as it would a new build.
  await page.evaluate(() => navigator.serviceWorker.register('/sw.js?next', { scope: '/' }))
}

test('a new version is announced without covering the heading or the navigation', async ({ page }) => {
  await login(page)
  await page.goto('/people')
  const heading = page.getByRole('heading', { level: 1, name: 'People' })
  await expect(heading).toBeVisible()
  await announceNewVersion(page)
  const search = page.getByRole('searchbox', { name: 'Search people' })
  await search.focus()

  const banner = page.getByRole('region', { name: 'A new version of GoTree is ready' })
  await expect(banner).toBeVisible()
  await expect(search).toBeFocused()
  const nav = page.getByRole('navigation', { name: 'Main navigation' })
  await expectApart(banner, heading)
  await expectApart(banner, nav)
  await expectApart(banner, page.locator('header'))
  await expectAccessible(page)

  await banner.getByRole('button', { name: 'Later' }).click()
  const later = page.getByRole('button', { name: /Update available/ })
  await expect(later).toBeVisible()
  await expectApart(later, nav)
  await expectApart(later, heading)
})
