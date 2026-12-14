import { expect, request, test, type Browser, type Page } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

function password() {
  return `pw-${crypto.randomUUID()}`
}

async function newUser(browser: Browser, baseURL: string | undefined) {
  const context = await browser.newContext({ baseURL, locale: 'en-US' })
  return { context, page: await context.newPage() }
}

async function signIn(page: Page, username: string, pw: string) {
  await page.goto('/')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password').fill(pw)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

async function createUser(page: Page, username: string, how: 'invite' | 'password', pw = '') {
  await page.getByRole('button', { name: '+ New user' }).click()
  const dialog = page.getByRole('dialog', { name: 'New user' })
  await dialog.getByLabel(/^Username/).fill(username)
  await dialog.getByLabel('Display name').fill(`${username} Example`)
  if (how === 'password') {
    await dialog.getByLabel('Set a temporary password').check()
    await dialog.getByLabel(/^Temporary password/).fill(pw)
  }
  await dialog.getByLabel(/^Access to/).selectOption('viewer')
  await dialog.getByRole('button', { name: /^Create/ }).click()
  await expect(dialog).toBeHidden()
}

test('invite a user, who chooses a password, then disable them', async ({ page, browser, baseURL }) => {
  await login(page)
  const name = unique('ada', page)
  await page.goto('/settings')
  await createUser(page, name, 'invite')
  const link = await page.getByLabel('Link', { exact: true }).inputValue()
  expect(link).toMatch(/\/set-password\/[A-Za-z0-9_-]{40,}$/)
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Done' }).click()
  const item = page.getByRole('list', { name: 'People' }).getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('Invited')

  const guest = await newUser(browser, baseURL)
  await guest.page.goto(link)
  await expect(guest.page.getByRole('heading', { name: 'Welcome to GoTree' })).toBeVisible()
  await expect(guest.page.getByLabel('Username')).toHaveValue(name)
  await expectAccessible(guest.page)
  const pw = password()
  await guest.page.getByLabel(/^New password/).fill(pw)
  await guest.page.getByLabel('Repeat password').fill(pw)
  await guest.page.getByRole('button', { name: 'Save password and sign in' }).click()
  await expect(guest.page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  // The link worked once.
  const again = await newUser(browser, baseURL)
  await again.page.goto(link)
  await expect(again.page.getByRole('heading', { name: 'This link does not work' })).toBeVisible()
  await again.context.close()

  await page.reload()
  await expect(item).not.toContainText('Invited')
  await item.getByRole('button', { name: /^Disable/ }).click()
  await page.getByRole('dialog', { name: 'Disable account' }).getByRole('button', { name: 'Disable' }).click()
  await expect(item).toContainText('Disabled')

  await guest.page.reload()
  await expect(guest.page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await signIn(guest.page, name, pw)
  await expect(guest.page.getByRole('alert')).toContainText('disabled')
  await guest.context.close()

  await item.getByRole('button', { name: /^Delete/ }).click()
  await page.getByRole('dialog', { name: 'Delete account' }).getByRole('button', { name: 'Delete' }).click()
  await expect(item).toBeHidden()
})

test('a temporary password is replaced after signing in', async ({ page, browser, baseURL }) => {
  await login(page)
  const name = unique('bob', page)
  const temp = password()
  await page.goto('/settings')
  await createUser(page, name, 'password', temp)

  const user = await newUser(browser, baseURL)
  await signIn(user.page, name, temp)
  await expect(user.page.getByRole('heading', { name: 'Choose your own password' })).toBeVisible()
  await expectAccessible(user.page)
  const own = password()
  await user.page.getByLabel('Current password').fill(temp)
  await user.page.getByLabel(/^New password/).fill(own)
  await user.page.getByLabel('Repeat password').fill(own)
  await user.page.getByRole('button', { name: 'Change password' }).click()
  await expect(user.page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  await user.page.goto('/settings')
  const account = user.page.getByRole('region', { name: 'Account' })
  await account.getByLabel(/^Display name/).fill(`${name} Renamed`)
  await account.getByRole('button', { name: 'Save name' }).click()
  await expect(account.getByText('Saved.')).toBeVisible()
  await expect(user.page.getByRole('region', { name: 'Users' })).toHaveCount(0)
  await expect(user.page.getByRole('region', { name: /^Members of/ })).toHaveCount(0)
  await expectAccessible(user.page)
  await user.context.close()
})

test('tree owners manage members', async ({ page }) => {
  await login(page)
  const name = unique('cy', page)
  await page.goto('/settings')
  await page.getByRole('button', { name: '+ New user' }).click()
  const dialog = page.getByRole('dialog', { name: 'New user' })
  await dialog.getByLabel(/^Username/).fill(name)
  await dialog.getByLabel(/^Access to/).selectOption('')
  await dialog.getByRole('button', { name: /^Create/ }).click()
  await page.getByRole('button', { name: 'Done' }).click()

  const members = page.getByRole('region', { name: /^Members of/ })
  await members.getByLabel(/^Username/).fill(name)
  await members.getByLabel('Role', { exact: true }).selectOption('editor')
  await members.getByRole('button', { name: 'Add member' }).click()
  const role = members.getByLabel(`Role of ${name}`)
  await expect(role).toHaveValue('editor')
  await role.selectOption('viewer')
  await expect(role).toHaveValue('viewer')
  await expectAccessible(page)

  // The tree keeps an owner.
  await members.getByLabel('Role of admin').selectOption('viewer')
  await expect(members.getByRole('alert')).toContainText('needs an owner')
  await page.reload()
  await expect(page.getByRole('region', { name: /^Members of/ }).getByLabel('Role of admin')).toHaveValue('owner')

  await page
    .getByRole('region', { name: /^Members of/ })
    .getByRole('button', { name: new RegExp(`^Remove.*${name}`) })
    .click()
  await page.getByRole('dialog', { name: 'Remove member' }).getByRole('button', { name: 'Remove' }).click()
  await expect(page.getByRole('region', { name: /^Members of/ }).getByLabel(`Role of ${name}`)).toBeHidden()
})

test('a service account works only through its API token', async ({ page, baseURL }) => {
  await login(page)
  const name = unique('diary', page)
  await page.goto('/settings')
  await page.getByRole('button', { name: '+ New service account' }).click()
  const create = page.getByRole('dialog', { name: 'New service account' })
  await create.getByLabel(/^Username/).fill(name)
  await create.getByLabel(/^Name/).fill('Voice diary')
  await create.getByLabel(/^Access to/).selectOption('editor')
  await create.getByRole('button', { name: /^Create/ }).click()

  const tokens = page.getByRole('dialog', { name: 'API tokens of Voice diary' })
  await tokens.getByLabel(/^Name/).fill('Phone')
  await tokens.getByLabel('Edit everything').check()
  await expectAccessible(page)
  await tokens.getByRole('button', { name: /Create token/ }).click()
  const token = await tokens.getByLabel('API token', { exact: true }).inputValue()
  expect(token).toMatch(/^gotree_/)
  await tokens.getByRole('button', { name: 'Close' }).click()

  const app = await request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } })
  expect((await app.post('/api/persons', { data: { givenNames: 'Diary', surname: name, sex: 'U' } })).status()).toBe(
    201,
  )
  expect((await app.get('/api/tokens')).status()).toBe(403)
  expect((await app.get('/api/account')).status()).toBe(403)
  const loginAttempt = await request.newContext({ baseURL })
  expect(
    (await loginAttempt.post('/api/auth/login', { data: { username: name, password: password() } })).status(),
  ).toBe(401)
  await loginAttempt.dispose()

  const item = page.getByRole('list', { name: 'Service accounts' }).getByRole('listitem').filter({ hasText: name })
  await expect(item.getByRole('button', { name: /^Reset password/ })).toHaveCount(0)
  await item.getByRole('button', { name: /^Disable/ }).click()
  await page.getByRole('dialog', { name: 'Disable account' }).getByRole('button', { name: 'Disable' }).click()
  await expect(item).toContainText('Disabled')
  expect((await app.get('/api/persons')).status()).toBe(401)
  await app.dispose()
})
