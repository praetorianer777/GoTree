import { expect, test } from '@playwright/test'
import { chooseTheme, expectAccessible, login, reflowProblems, unique } from './helpers'

const combos = [
  { palette: 'forest', mode: 'light' },
  { palette: 'forest', mode: 'dark' },
  { palette: 'paper', mode: 'light' },
  { palette: 'paper', mode: 'dark' },
] as const

for (const { palette, mode } of combos) {
  test(`the key pages pass the checks in ${palette} ${mode}`, async ({ page }) => {
    test.setTimeout(180_000)
    await page.addInitScript(
      ([p, m]) => {
        localStorage.setItem('gotree-palette', p)
        localStorage.setItem('gotree-theme', m)
      },
      [palette, mode],
    )

    await page.goto('/')
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in' })).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('data-theme', palette)
    if (mode === 'dark') await expect(page.locator('html')).toHaveClass(/dark/)
    else await expect(page.locator('html')).not.toHaveClass(/dark/)
    await test.step('login', () => expectAccessible(page))

    await login(page)
    const surname = unique('Theme', page)
    const anna = await (
      await page.request.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })
    ).json()
    await page.request.post(`/api/persons/${anna.id}/relatives`, {
      data: { relation: 'parent', person: { givenNames: 'Hans', surname, sex: 'M' } },
    })

    for (const path of ['/', '/people', `/people/${anna.id}`, `/tree?root=${anna.id}`, '/settings']) {
      await test.step(path, async () => {
        await page.goto(path)
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
        await page.waitForLoadState('networkidle')
        await expectAccessible(page)
      })
    }
  })
}

test('switch the theme in Settings and keep the mode in step with the account menu', async ({ page }) => {
  await login(page)
  await page.goto('/settings/appearance')
  const html = page.locator('html')
  await expect(html).toHaveAttribute('data-theme', 'forest')
  const forest = page.getByRole('radio', { name: /^Forest/ })
  const paper = page.getByRole('radio', { name: /^Paper & ink/ })
  await expect(forest).toBeChecked()

  await paper.check()
  await expect(html).toHaveAttribute('data-theme', 'paper')
  const heading = page.getByRole('heading', { level: 1, name: 'Settings' })
  await expect(heading).toHaveCSS('font-family', /Fraunces/)
  await page.reload()
  await expect(html).toHaveAttribute('data-theme', 'paper')
  await expect(paper).toBeChecked()

  // The mode buttons are labels around visually hidden radios.
  await page.locator('label').filter({ has: page.getByRole('radio', { name: 'Dark' }) }).click()
  await expect(page.getByRole('radio', { name: 'Dark' })).toBeChecked()
  await expect(html).toHaveClass(/dark/)
  await expectAccessible(page)

  await chooseTheme(page, 'Light')
  await expect(html).not.toHaveClass(/dark/)
  await expect(page.getByRole('radio', { name: 'Light' })).toBeChecked()

  await forest.check()
  await expect(html).toHaveAttribute('data-theme', 'forest')
  await expect(heading).not.toHaveCSS('font-family', /Fraunces/)
})

test.describe('at 320 px', () => {
  test.use({ viewport: { width: 320, height: 640 } })

  test('the sign-in page reflows in both themes', async ({ page }) => {
    for (const palette of ['forest', 'paper']) {
      await page.addInitScript((p) => localStorage.setItem('gotree-palette', p), palette)
      await page.goto('/')
      await expect(page.getByRole('heading', { level: 1, name: 'Sign in' })).toBeVisible()
      await expect(page.locator('html')).toHaveAttribute('data-theme', palette)
      const problems = await reflowProblems(page)
      expect(problems, problems.join('\n')).toEqual([])
    }
  })
})
