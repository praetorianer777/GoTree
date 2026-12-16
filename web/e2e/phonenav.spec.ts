import { expect, test, type Page } from '@playwright/test'
import { chooseTheme, expectAccessible, login } from './helpers'

const barPages = [
  { name: 'Home', path: '/' },
  { name: 'People', path: '/people' },
  { name: 'Tree', path: '/tree' },
  { name: 'Sources', path: '/sources' },
]

const sheetPages = [
  { name: 'Photos & media', path: '/media' },
  { name: 'Stories', path: '/stories' },
  { name: 'Heirlooms', path: '/heirlooms' },
  { name: 'Migration map', path: '/map' },
  { name: 'Statistics', path: '/stats' },
  { name: 'Transcribe', path: '/transcribe' },
  { name: 'Research', path: '/research' },
  { name: 'Relationships', path: '/relationship' },
  { name: 'Data quality', path: '/quality' },
  { name: 'Sharing', path: '/sharing' },
  { name: 'Import & export', path: '/import-export' },
  { name: 'Settings', path: '/settings/account' },
]

const nav = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' })
const more = (page: Page) => nav(page).getByRole('button', { name: 'More', exact: true })
const sheet = (page: Page) => page.getByRole('dialog', { name: 'More pages' })

test.describe('phone navigation', () => {
  test.skip(({ isMobile }) => !isMobile, 'the bottom bar and its sheet are for phones')

  test('reaches every page through the bar or the More sheet', async ({ page }) => {
    await login(page)

    for (const { name, path } of barPages) {
      await nav(page).getByRole('link', { name, exact: true }).click()
      await expect(page).toHaveURL(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await expect(more(page)).not.toHaveAttribute('aria-current')
    }

    for (const { name, path } of sheetPages) {
      await more(page).click()
      await expect(sheet(page)).toBeVisible()
      await sheet(page).getByRole('link', { name, exact: true }).click()
      await expect(page).toHaveURL(path)
      await expect(sheet(page)).toBeHidden()
      // Focus moves on to the new page: its heading, or the main region on
      // pages that are still loading when it arrives (statistics).
      await expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('main'))).toBe(true)
      await expect(more(page)).toHaveAttribute('aria-current', 'true')
    }
  })

  test('the sheet closes on Escape and a tap outside, and focus returns to More', async ({ page }) => {
    await login(page)

    await more(page).click()
    await expect(sheet(page)).toBeVisible()
    await expect(sheet(page).getByRole('button', { name: 'Close' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(sheet(page)).toBeHidden()
    await expect(more(page)).toBeFocused()

    await more(page).click()
    await expect(sheet(page)).toBeVisible()
    await page.mouse.click(195, 20)
    await expect(sheet(page)).toBeHidden()
    await expect(more(page)).toBeFocused()

    await nav(page).getByRole('link', { name: 'People', exact: true }).click()
    await more(page).click()
    await expect(sheet(page)).toBeVisible()
    await page.goBack()
    await expect(page).toHaveURL('/')
    await expect(sheet(page)).toBeHidden()
  })

  test('the open sheet passes the checks with 44px targets, light and dark', async ({ page }) => {
    await login(page)
    for (const mode of ['Light', 'Dark'] as const) {
      await chooseTheme(page, mode)
      await page.goto('/stories')
      await more(page).click()
      await expect(sheet(page)).toBeVisible()
      await expect(sheet(page).getByRole('link', { name: 'Stories' })).toHaveAttribute('aria-current', 'page')

      const targets = [
        ...(await sheet(page).getByRole('link').all()),
        sheet(page).getByRole('button', { name: 'Close' }),
      ]
      // The sheet slides in; measured mid-transition a 44px target can come out at 43.99998.
      await sheet(page).evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)))
      for (const target of targets) {
        const box = await target.boundingBox()
        expect(Math.round(box?.height ?? 0), await target.innerText()).toBeGreaterThanOrEqual(44)
        expect(Math.round(box?.width ?? 0)).toBeGreaterThanOrEqual(44)
      }
      await expectAccessible(page)
      await page.keyboard.press('Escape')
      await expect(sheet(page)).toBeHidden()
    }
  })
})

test('the desktop sidebar has no More tab and lists every page', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'checks the sidebar')
  await login(page)
  await expect(more(page)).toBeHidden()
  for (const { name } of [...barPages, ...sheetPages]) {
    await expect(nav(page).getByRole('link', { name, exact: true })).toBeVisible()
  }
})
