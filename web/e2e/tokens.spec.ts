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
  await dialog.getByLabel('Edit everything').check()
  await expectAccessible(page)
  await dialog.getByRole('button', { name: /Create token/ }).click()
  const token = await page.getByLabel('API token', { exact: true }).inputValue()
  expect(token).toMatch(/^gotree_[A-Za-z0-9_-]{40,}$/)
  await expectAccessible(page)

  // A script: no cookies, only the token.
  const script = await request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } })
  const created = await script.post('/api/persons', { data: { givenNames: 'Script', surname: name, sex: 'U' } })
  expect(created.status()).toBe(201)
  expect((await script.post('/api/tokens', { data: { name: 'more', scopes: ['persons:write'] } })).status()).toBe(403)

  await page.getByRole('button', { name: 'Done' }).click()
  await page.reload()
  const item = page.getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('Edit everything')
  await expect(item).toContainText('last used')
  await item.getByRole('button', { name: /^Revoke/ }).click()
  await page.getByRole('dialog', { name: 'Revoke API token' }).getByRole('button', { name: 'Revoke' }).click()
  await expect(item).toContainText('revoked')
  await expectAccessible(page)

  expect((await script.get('/api/persons')).status()).toBe(401)
  await script.dispose()
})

test('a companion app token sends stories but changes nothing else', async ({ page, baseURL }) => {
  await login(page)
  const name = unique('Companion', page)

  await page.goto('/settings')
  await page.getByRole('button', { name: '+ New API token' }).click()
  const dialog = page.getByRole('dialog', { name: 'New API token' })
  await dialog.getByLabel(/^Name/).fill(name)
  await dialog.getByLabel('Companion app: stories and recordings').check()
  await dialog.getByLabel('Custom').check()
  await expect(dialog.getByLabel(/^Stories/)).toHaveValue('write')
  await expect(dialog.getByLabel(/^Only its own content/)).toBeChecked()
  await expect(dialog.getByLabel(/^Private data/)).not.toBeChecked()
  await expectAccessible(page)
  await dialog.getByLabel('Companion app: stories and recordings').check()
  await dialog.getByRole('button', { name: /Create token/ }).click()
  const token = await page.getByLabel('API token', { exact: true }).inputValue()

  const app = await request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } })
  const story = await app.put(`/api/stories/by-external/${encodeURIComponent(name)}`, { data: { title: name } })
  expect(story.status()).toBe(201)
  const refused = await app.post('/api/persons', { data: { givenNames: 'X', surname: name, sex: 'U' } })
  expect(refused.status()).toBe(403)
  expect(((await refused.json()) as { missingScopes: string[] }).missingScopes).toEqual(['persons:write'])
  await app.dispose()

  await page.getByRole('button', { name: 'Done' }).click()
  await page.reload()
  const item = page.getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('Companion app: stories and recordings')
  await expect(item).toContainText('last used')
  await expectAccessible(page)
})
