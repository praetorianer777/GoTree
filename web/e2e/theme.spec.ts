import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'
import {
  axeProblems,
  chooseTheme,
  expectAccessible,
  fontSizeProblems,
  login,
  nonTextContrastProblems,
  reflowProblems,
  unique,
} from './helpers'

test('dark theme is remembered and keeps contrast on the main pages', async ({ page }) => {
  await login(page)
  const surname = unique('Dark', page)
  const anna = await (await page.request.post('/api/persons', { data: { givenNames: 'Anna', surname } })).json()

  await chooseTheme(page, 'Dark')
  await expect(page.locator('html')).toHaveClass(/dark/)
  await page.reload()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await page.getByRole('button', { name: /account menu/ }).click()
  await expect(page.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')

  const paths = [
    '/',
    '/people',
    `/people/${anna.id}`,
    `/tree?root=${anna.id}`,
    '/stories',
    '/sources',
    '/quality',
    '/relationship',
    '/import-export',
    '/settings',
  ]
  for (const path of paths) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expectAccessible(page)
  }

  await chooseTheme(page, 'Light')
  await expect(page.locator('html')).not.toHaveClass(/dark/)
})

test('download a backup', async ({ page }) => {
  await login(page)
  await page.goto('/settings/backup')
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: 'Download backup' }).click()])
  expect(download.suggestedFilename()).toMatch(/^gotree-backup-\d{8}-\d{4}\.zip$/)
  // A zip starts with PK\3\4; the content is tested in Go.
  const zip = readFileSync((await download.path())!)
  expect(zip.subarray(0, 4).toString('latin1')).toBe('PK\x03\x04')
})

test('the account menu works by keyboard and passes the checks while open', async ({ page }) => {
  await login(page)
  const button = page.getByRole('button', { name: /account menu/ })
  await button.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menu', { name: 'Signed in as admin' })).toBeVisible()
  await expect(page.getByRole('menuitemradio', { name: 'System' })).toBeFocused()
  await page.keyboard.press('ArrowUp')
  await expect(page.getByRole('menuitem', { name: 'Log out' })).toBeFocused()

  const problems = [
    ...(await axeProblems(page)),
    ...(await nonTextContrastProblems(page)),
    ...(await fontSizeProblems(page)),
    ...(await reflowProblems(page)),
  ]
  expect(problems, problems.join('\n')).toEqual([])

  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toBeHidden()
  await expect(button).toBeFocused()
  await expect(button).toHaveAttribute('aria-expanded', 'false')

  await page.keyboard.press('Enter')
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowUp')
  await expect(page.getByRole('menuitem', { name: 'Settings' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  await expect(page.getByRole('menu')).toBeHidden()
})
