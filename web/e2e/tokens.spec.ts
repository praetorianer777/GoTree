import { expect, request, test } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

test('create an API token, use it from a script and revoke it', async ({ page, baseURL }) => {
  await login(page)
  const name = unique('Diary', page)

  await page.goto('/settings')
  await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
  await page.getByRole('button', { name: '+ New API token' }).click()
  const dialog = page.getByRole('dialog', { name: 'New API token' })
  await dialog.getByLabel(/^Name/).fill(name)
  await dialog.getByLabel('Read and edit').check()
  await expectAccessible(page)
  await dialog.getByRole('button', { name: /Create token/ }).click()
  const token = await page.getByLabel('API token', { exact: true }).inputValue()
  expect(token).toMatch(/^gotree_[A-Za-z0-9_-]{40,}$/)
  await expectAccessible(page)

  // A script: no cookies, only the token.
  const script = await request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } })
  const created = await script.post('/api/persons', { data: { givenNames: 'Script', surname: name, sex: 'U' } })
  expect(created.status()).toBe(201)
  expect((await script.post('/api/tokens', { data: { name: 'more', role: 'edit' } })).status()).toBe(403)

  await page.getByRole('button', { name: 'Done' }).click()
  await page.reload()
  const item = page.getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('Read and edit')
  await expect(item).toContainText('last used')
  await item.getByRole('button', { name: /^Revoke/ }).click()
  await page.getByRole('dialog', { name: 'Revoke API token' }).getByRole('button', { name: 'Revoke' }).click()
  await expect(item).toContainText('revoked')
  await expectAccessible(page)

  expect((await script.get('/api/persons')).status()).toBe(401)
  await script.dispose()
})
