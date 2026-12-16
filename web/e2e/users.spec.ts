import { expect, request, test, type Browser, type Page } from '@playwright/test'
import { adminPassword, expectAccessible, login, unique } from './helpers'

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

/** Invites someone from People & access and returns the link or temporary password shown once. */
async function invite(
  page: Page,
  username: string,
  {
    how = 'invite',
    role = 'viewer',
    admin = false,
  }: { how?: 'invite' | 'password'; role?: string; admin?: boolean } = {},
) {
  await page.goto('/settings/people')
  await page.getByRole('button', { name: '+ Invite someone' }).click()
  const dialog = page.getByRole('dialog', { name: 'Invite someone' })
  await dialog.getByLabel(/^Display name/).fill(`${username} Example`)
  await dialog.getByLabel(/^Username/).fill(username)
  await dialog.getByLabel(/^Role in/).selectOption(role)
  if (how === 'password') await dialog.getByLabel('Set a temporary password').check()
  if (admin) await dialog.getByLabel(/^Administrator/).check()
  if (admin) await dialog.getByLabel(/^Your password/).fill(adminPassword)
  await expectAccessible(page)
  await dialog.getByRole('button', { name: /^Create (invitation|account)/ }).click()
  const secret = dialog.getByLabel(how === 'invite' ? 'Link' : 'Temporary password', { exact: true })
  await expect(secret).toBeVisible()
  const value = await secret.inputValue()
  await expectAccessible(page)
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(dialog).toBeHidden()
  return value
}

const row = (page: Page, name: string, list = 'People') =>
  page.getByRole('list', { name: list }).getByRole('listitem').filter({ hasText: name })

async function menuAction(page: Page, item: ReturnType<typeof row>, action: string) {
  await item.getByRole('button', { name: /^More actions for/ }).click()
  await page.getByRole('menuitem', { name: action, exact: true }).click()
}

test('invite someone, who chooses a password, then disable them', async ({ page, browser, baseURL }) => {
  await login(page)
  const name = unique('ada', page)
  const link = await invite(page, name)
  expect(link).toMatch(/\/set-password\/[A-Za-z0-9_-]{40,}$/)
  const item = row(page, name)
  await expect(item).toContainText('Invited')
  await expect(item.getByLabel(/^Role of/)).toHaveValue('viewer')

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
  await menuAction(page, item, 'Disable')
  await page.getByRole('dialog', { name: 'Disable account' }).getByRole('button', { name: 'Disable' }).click()
  await expect(item).toContainText('Disabled')

  await guest.page.reload()
  await expect(guest.page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await signIn(guest.page, name, pw)
  await expect(guest.page.getByRole('alert')).toContainText('disabled')
  await guest.context.close()

  await menuAction(page, item, 'Delete')
  await page.getByRole('dialog', { name: 'Delete account' }).getByRole('button', { name: 'Delete' }).click()
  await expect(item).toBeHidden()
})

test('a temporary password is replaced after signing in', async ({ page, browser, baseURL }) => {
  await login(page)
  const name = unique('bob', page)
  const temp = await invite(page, name, { how: 'password' })
  expect(temp).toMatch(/^[a-z2-9]{4}-[a-z2-9]{4}-[a-z2-9]{4}$/)
  await expect(row(page, name)).toContainText('Temporary password')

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
  await expect(user.page).toHaveURL('/settings/account')
  const account = user.page.getByRole('region', { name: 'Account' })
  await account.getByLabel(/^Display name/).fill(`${name} Renamed`)
  await account.getByRole('button', { name: 'Save name' }).click()
  await expect(account.getByText('Saved.')).toBeVisible()
  const tabs = user.page.getByRole('navigation', { name: 'Settings sections' })
  await expect(tabs.getByRole('link')).toHaveText(['My account', 'Appearance', 'Apps & integrations'])
  await user.page.goto('/settings/people')
  await expect(user.page).toHaveURL('/settings/account')
  await expectAccessible(user.page)
  await user.context.close()
})

test('administrators give and take access in the one list', async ({ page }) => {
  await login(page)
  const name = unique('cy', page)
  await invite(page, name, { role: '' })
  const item = row(page, name)
  const role = item.getByLabel(`Role of ${name} Example`)
  await expect(role).toHaveValue('')
  await role.selectOption('editor')
  await expect(role).toHaveValue('editor')
  await role.selectOption('viewer')
  await expect(role).toHaveValue('viewer')
  await expectAccessible(page)

  // The tree keeps an owner.
  const own = row(page, '(you)').getByLabel(/^Role of/)
  await own.selectOption('viewer')
  await expect(page.getByRole('region', { name: 'People & access' }).getByRole('alert')).toContainText('needs an owner')
  await page.reload()
  await expect(own).toHaveValue('owner')

  await menuAction(page, item, 'Remove from tree')
  await page.getByRole('dialog', { name: 'Remove from tree' }).getByRole('button', { name: 'Remove' }).click()
  await expect(role).toHaveValue('')

  // The last administrator stays one.
  await menuAction(page, row(page, '(you)'), 'Remove administrator')
  const dialog = page.getByRole('dialog', { name: 'Remove administrator' })
  await dialog.getByRole('button', { name: 'Remove administrator' }).click()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(row(page, '(you)')).toContainText('Administrator')
})

test('tree owners who are not administrators manage the members only', async ({ page, browser, baseURL }) => {
  await login(page)
  const owner = unique('own', page)
  const other = unique('oth', page)
  const temp = await invite(page, owner, { how: 'password', role: 'owner' })
  await invite(page, other, { role: '' })

  const user = await newUser(browser, baseURL)
  await signIn(user.page, owner, temp)
  const own = password()
  await user.page.getByLabel('Current password').fill(temp)
  await user.page.getByLabel(/^New password/).fill(own)
  await user.page.getByLabel('Repeat password').fill(own)
  await user.page.getByRole('button', { name: 'Change password' }).click()
  await expect(user.page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()

  await user.page.goto('/settings/people')
  await expect(user.page.getByRole('button', { name: '+ Invite someone' })).toHaveCount(0)
  await expect(row(user.page, other)).toHaveCount(0)
  await user.page.getByRole('button', { name: '+ Add an existing account' }).click()
  const add = user.page.getByRole('dialog', { name: 'Add an existing account' })
  await add.getByLabel(/^Username/).fill(other)
  await add.getByLabel(/^Role in/).selectOption('editor')
  await expectAccessible(user.page)
  await add.getByRole('button', { name: /^Add member/ }).click()
  const item = row(user.page, other)
  await expect(item.getByLabel(/^Role of/)).toHaveValue('editor')
  await item.getByRole('button', { name: /^More actions for/ }).click()
  await expect(user.page.getByRole('menuitem')).toHaveText(['Remove from tree'])
  await expectAccessible(user.page)
  // The focus check tabbed out of the menu, which closed it.
  await menuAction(user.page, item, 'Remove from tree')
  await user.page.getByRole('dialog', { name: 'Remove from tree' }).getByRole('button', { name: 'Remove' }).click()
  await expect(item).toHaveCount(0)
  await expect(
    user.page.getByRole('navigation', { name: 'Settings sections' }).getByRole('link', { name: 'Backup' }),
  ).toHaveCount(0)
  await user.context.close()

  // Another owner would let the admin give up theirs in the other tests.
  await page.goto('/settings/people')
  await menuAction(page, row(page, owner), 'Delete')
  await page.getByRole('dialog', { name: 'Delete account' }).getByRole('button', { name: 'Delete' }).click()
  await expect(row(page, owner)).toHaveCount(0)
})

test('a service account works only through its API token', async ({ page, baseURL }) => {
  await login(page)
  const name = unique('diary', page)
  await page.goto('/settings/apps')
  await page.getByRole('button', { name: '+ New service account' }).click()
  const create = page.getByRole('dialog', { name: 'New service account' })
  await create.getByLabel(/^Username/).fill(name)
  await create.getByLabel(/^Name/).fill('Voice diary')
  await create.getByLabel(/^Role in/).selectOption('editor')
  await create.getByRole('button', { name: /^Create/ }).click()

  const tokens = page.getByRole('dialog', { name: 'API tokens of Voice diary' })
  await tokens.getByLabel(/^Name/).fill('Phone')
  await tokens.getByLabel('Edit everything').check()
  await tokens.getByLabel(/^Your password/).fill(adminPassword)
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

  await page.goto('/settings/people')
  await expect(row(page, name)).toHaveCount(0)
  await page.goto('/settings/apps')
  const item = row(page, name, 'Service accounts')
  await item.getByRole('button', { name: /^More actions for/ }).click()
  await expect(page.getByRole('menuitem', { name: 'Reset password' })).toHaveCount(0)
  await page.getByRole('menuitem', { name: 'Disable', exact: true }).click()
  await page.getByRole('dialog', { name: 'Disable account' }).getByRole('button', { name: 'Disable' }).click()
  await expect(item).toContainText('Disabled')
  expect((await app.get('/api/persons')).status()).toBe(401)
  await app.dispose()
})
