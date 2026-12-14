import { expect, type Page, test } from '@playwright/test'
import { login, unique } from './helpers'

const tile = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=', 'base64')

/** Collects what the browser refuses under the page's Content-Security-Policy. */
function watchViolations(page: Page) {
  const violations: string[] = []
  page.on('console', (msg) => {
    if (msg.text().includes('Content Security Policy')) violations.push(`${page.url()}: ${msg.text()}`)
  })
  return violations
}

test('the app runs under its content security policy', async ({ page, browser }) => {
  await page.route('https://tile.openstreetmap.org/**', (route) => route.fulfill({ contentType: 'image/png', body: tile }))
  const violations = watchViolations(page)
  await login(page)
  const response = await page.request.get('/people')
  expect(response.headers()['content-security-policy']).toContain("script-src 'self';")

  const surname = unique('Policy', page)
  const api = page.request
  const place = await (await api.post('/api/places', { data: { name: `Kiel${surname}`, lat: 54.32, lng: 10.13 } })).json()
  const anna = await (await api.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '1850', placeId: place.id } })
  await api.post('/api/events', { data: { personId: anna.id, type: 'DEAT', date: '1920' } })

  for (const path of [
    '/',
    '/people',
    `/people/${anna.id}`,
    `/tree?person=${anna.id}`,
    '/chart',
    '/stats',
    '/map',
    '/sources',
    '/heirlooms',
    '/stories',
    '/media',
    '/relationship',
    '/quality',
    '/research',
    '/transcribe',
    '/sharing',
    '/import-export',
    '/settings',
  ]) {
    await page.goto(path)
    await expect(page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
    await page.waitForLoadState('networkidle')
  }

  const link = await (
    await api.post('/api/share-links', { data: { label: surname, scope: 'tree', privacy: 'deceased', expiresOn: '' } })
  ).json()
  const visitor = await (await browser.newContext()).newPage()
  const visitorViolations = watchViolations(visitor)
  await visitor.goto(`/share/${link.token}`)
  await expect(visitor.getByText('Read-only view')).toBeVisible()
  await visitor.waitForLoadState('networkidle')
  await visitor.context().close()

  expect([...violations, ...visitorViolations]).toEqual([])
})

test('logging out clears the cache and returns to the sign-in form', async ({ page }) => {
  const violations = watchViolations(page)
  await login(page)
  const logout = page.waitForResponse('/api/auth/logout')
  await page.getByRole('button', { name: /account menu/ }).click()
  await page.getByRole('menuitem', { name: 'Log out' }).click()
  expect(await (await logout).headerValue('clear-site-data')).toBe('"cache"')
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await login(page)
  expect(violations).toEqual([])
})
