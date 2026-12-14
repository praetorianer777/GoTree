import { expect, test } from '@playwright/test'
import { adminPassword, expectAccessible } from './helpers'

test('the admin from the environment chooses a new password first', async ({ page, request }) => {
  await page.goto('/')
  await page.getByLabel('Username').fill('admin')
  await page.getByLabel('Password').fill('e2e bootstrap horse')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Choose your own password' })).toBeVisible()
  await expectAccessible(page)

  // The server refuses everything else until then, not only the app.
  expect((await page.request.get('/api/persons')).status()).toBe(403)

  await page.getByLabel('Current password').fill('e2e bootstrap horse')
  await page.getByLabel(/^New password/).fill(adminPassword)
  await page.getByLabel('Repeat password').fill(adminPassword)
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
  expect((await page.request.get('/api/persons')).status()).toBe(200)

  const old = await request.post('/api/auth/login', { data: { username: 'admin', password: 'e2e bootstrap horse' } })
  expect(old.status()).toBe(401)
})
