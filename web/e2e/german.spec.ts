import { expect, test, type Page } from '@playwright/test'
import { expectAccessible, reflowProblems, unique } from './helpers'

// German words are longer; these runs catch what overflows or wraps badly.
test.use({ locale: 'de-DE' })

async function anmelden(page: Page) {
  await page.goto('/')
  await expect(page.locator('html')).toHaveAttribute('lang', 'de')
  await page.getByLabel('Benutzername').fill('admin')
  await page.getByLabel('Passwort').fill('e2e correct horse')
  await page.getByRole('button', { name: 'Anmelden' }).click()
  await expect(page.getByRole('navigation', { name: 'Hauptnavigation' })).toBeVisible()
}

async function family(page: Page) {
  const surname = unique('Deutsch', page)
  const api = page.request
  const anna = await (await api.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: 'ABT 12 MAR 1890' } })
  await api.post(`/api/persons/${anna.id}/relatives`, {
    data: { relation: 'parent', person: { givenNames: 'Hans', surname, sex: 'M' } },
  })
  return { anna, surname }
}

test('the key pages pass the checks in German', async ({ page }) => {
  test.setTimeout(180_000)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Anmelden' })).toBeVisible()
  await test.step('login', () => expectAccessible(page))

  await anmelden(page)
  const { anna, surname } = await family(page)

  for (const path of ['/', '/people', `/people/${anna.id}`, `/tree?root=${anna.id}`, '/settings']) {
    await test.step(path, async () => {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await page.waitForLoadState('networkidle')
      await expectAccessible(page)
    })
  }

  await page.goto(`/people/${anna.id}`)
  await expect(page.getByRole('heading', { level: 1, name: `Anna ${surname}` })).toBeVisible()
  await expect(page.getByText('um 12. März 1890', { exact: true })).toBeVisible()
})

test('switch the language in Settings and keep it', async ({ page }) => {
  await anmelden(page)
  await page.goto('/settings/appearance')
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible()
  const browser = page.getByRole('radio', { name: 'Browsersprache' })
  await expect(browser).toBeChecked()

  // The segments are labels around visually hidden radios.
  await page
    .locator('label')
    .filter({ has: page.getByRole('radio', { name: 'English' }) })
    .click()
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await expect(page.getByRole('radio', { name: 'English' })).toBeChecked()

  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'People' }).first()).toBeVisible()
  await expectAccessible(page)

  // The account menu offers the same choice.
  await page.getByRole('button', { name: /account menu/ }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'de')
  await expect(page.getByRole('radio', { name: 'Deutsch' })).toBeChecked()
  expect(await page.evaluate(() => localStorage.getItem('gotree-language'))).toBe('de')

  await page
    .locator('label')
    .filter({ has: page.getByRole('radio', { name: 'Browsersprache' }) })
    .click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'de')
  expect(await page.evaluate(() => localStorage.getItem('gotree-language'))).toBeNull()
})

test.describe('in English', () => {
  test.use({ locale: 'en-US' })

  test('the sign-in page switches to German and remembers it', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in' })).toBeVisible()
    await page.getByRole('group', { name: 'Language' }).getByRole('button', { name: 'Deutsch' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Anmelden' })).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('lang', 'de')
    await page.reload()
    await expect(page.getByRole('heading', { level: 1, name: 'Anmelden' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Deutsch' })).toHaveAttribute('aria-pressed', 'true')
  })
})

test.describe('at 320 px', () => {
  test.use({ viewport: { width: 320, height: 640 } })

  test('the main pages reflow in German', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { level: 1, name: 'Anmelden' })).toBeVisible()
    expect.soft(await reflowProblems(page)).toEqual([])

    await anmelden(page)
    const { anna } = await family(page)
    const paths = [
      '/',
      '/people',
      `/people/${anna.id}`,
      `/tree?root=${anna.id}`,
      `/tree?root=${anna.id}&mode=list`,
      '/chart',
      '/stats',
      '/sources',
      '/stories',
      '/heirlooms',
      '/media',
      '/relationship',
      '/quality',
      '/research',
      '/transcribe',
      '/sharing',
      '/import-export',
      '/settings',
    ]
    for (const path of paths) {
      await test.step(path, async () => {
        await page.goto(path)
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
        await page.waitForLoadState('networkidle')
        const problems = await reflowProblems(page)
        expect.soft(problems, `${path}\n${problems.join('\n')}`).toEqual([])
      })
    }
  })
})
