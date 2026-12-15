import { expect, test } from '@playwright/test'
import { expectAccessible, login } from './helpers'

const tabs = [
  { name: 'My account', path: '/settings/account', heading: 'Account' },
  { name: 'Appearance', path: '/settings/appearance', heading: 'Appearance' },
  { name: 'People & access', path: '/settings/people', heading: 'People & access' },
  { name: 'Apps & integrations', path: '/settings/apps', heading: 'API tokens' },
  { name: 'Backup', path: '/settings/backup', heading: 'Backup' },
]

test('the tabs of Settings work by keyboard and keep the focus', async ({ page }) => {
  await login(page)
  await page.goto('/settings')
  await expect(page).toHaveURL('/settings/account')
  const nav = page.getByRole('navigation', { name: 'Settings sections' })
  await expect(nav.getByRole('link')).toHaveText(tabs.map((t) => t.name))
  for (const tab of tabs) await expect(nav.getByRole('link', { name: tab.name })).toBeInViewport()

  await nav.getByRole('link', { name: 'My account' }).focus()
  for (const tab of tabs.slice(1)) {
    await page.keyboard.press('Tab')
    await expect(nav.getByRole('link', { name: tab.name })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(tab.path)
    await expect(nav.getByRole('link', { name: tab.name })).toHaveAttribute('aria-current', 'page')
    await expect(page.getByRole('heading', { level: 2, name: tab.heading })).toBeVisible()
    await expect(nav.getByRole('link', { name: tab.name })).toBeFocused()
    await expect(page).toHaveTitle(`${tab.name} · Settings · GoTree`)
  }

  await page.goBack()
  await expect(page).toHaveURL('/settings/apps')
})

for (const mode of ['light', 'dark'] as const) {
  test(`every tab of Settings passes the checks in ${mode} mode`, async ({ page }) => {
    test.setTimeout(120_000)
    await page.addInitScript((m) => localStorage.setItem('gotree-theme', m), mode)
    await login(page)
    for (const tab of tabs) {
      await test.step(tab.name, async () => {
        await page.goto(tab.path)
        await expect(page.getByRole('heading', { level: 2, name: tab.heading })).toBeVisible()
        await page.waitForLoadState('networkidle')
        await expectAccessible(page)
      })
    }
    await page.goto('/settings/people')
    await page
      .getByRole('button', { name: /^More actions for/ })
      .first()
      .click()
    await expect(page.getByRole('menu')).toBeVisible()
    await expectAccessible(page)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: '+ Invite someone' }).click()
    await expect(page.getByRole('dialog', { name: 'Invite someone' })).toBeVisible()
    await expectAccessible(page)
  })
}

test('on a phone the menu of the last row opens upwards, clear of the bottom bar', async ({ page, isMobile }) => {
  test.skip(!isMobile, 'the bottom bar is for phones')
  await login(page)
  await page.goto('/settings/people')
  const buttons = page.getByRole('list', { name: 'People' }).getByRole('button', { name: /^More actions for/ })
  await expect(buttons.first()).toBeVisible()

  const menu = page.getByRole('menu')
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const last = buttons.last()
  await last.click()
  await expect(menu).toBeVisible()
  const button = (await last.boundingBox())!
  const box = (await menu.boundingBox())!
  const bar = (await page.getByRole('navigation', { name: 'Main navigation' }).boundingBox())!
  const viewport = page.viewportSize()!
  expect(box.y + box.height).toBeLessThanOrEqual(button.y)
  expect(box.y).toBeGreaterThanOrEqual(0)
  expect(box.y + box.height).toBeLessThanOrEqual(bar.y)
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(viewport.width)
  await expect(menu.getByRole('menuitem').last()).toBeInViewport()
  await expectAccessible(page)
})
