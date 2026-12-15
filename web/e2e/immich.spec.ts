import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { fakeImmichAssets, fakeImmichKey, fakeImmichLimitedKey, fakeImmichPeople } from './fake-immich'
import { expectAccessible, login, unique } from './helpers'

const immichURL = () => {
  const url = process.env.E2E_IMMICH_URL
  if (!url) throw new Error('the fake Immich is not running (see global-setup.ts)')
  return url
}

const [annaInImmich, karlInImmich] = fakeImmichPeople

async function setUpImmich(api: APIRequestContext, key = fakeImmichKey) {
  const res = await api.put('/api/immich/settings', { data: { url: immichURL(), apiKey: key } })
  expect(res.status()).toBe(200)
}

/**
 * The desktop and phone runs share one tree, and an Immich person can be
 * linked to only one person in it: whoever has them now lets go.
 */
async function freeInImmich(api: APIRequestContext, anyPersonId: number, immichId: string) {
  const res = await api.get(`/api/persons/${anyPersonId}/immich/candidates?limit=200`)
  const { candidates } = (await res.json()) as { candidates: { id: string; linkedTo: { id: number } | null }[] }
  const holder = candidates.find((c) => c.id === immichId)?.linkedTo
  if (holder) await api.delete(`/api/persons/${holder.id}/immich`)
}

/**
 * Photos from Immich are found again by their asset id, so the desktop and
 * phone runs, which share one tree, each start without them.
 */
async function forgetImmichPhotos(api: APIRequestContext) {
  const titles = new Set(fakeImmichAssets.map((a) => a.fileName.replace(/\.[^.]+$/, '')))
  const list = (await (await api.get('/api/media?limit=500')).json()) as { id: number; title: string }[]
  for (const m of list.filter((m) => titles.has(m.title))) {
    const full = (await (await api.get(`/api/media/${m.id}`)).json()) as { immichAssetId: string | null }
    if (full.immichAssetId) await api.delete(`/api/media/${m.id}`)
  }
}

async function immichOutage(api: APIRequestContext, on: boolean) {
  expect((await api.post(`${immichURL()}/__fake/outage?on=${on ? 1 : 0}`)).status()).toBe(204)
}

async function family(page: Page, base: string) {
  const surname = unique(base, page)
  const api = page.request
  const anna = (await (
    await api.post('/api/persons', { data: { givenNames: 'Anna', surname: 'Müller', sex: 'F' } })
  ).json()) as {
    id: number
  }
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '12 MAR 1950' } })
  const karl = (await (
    await api.post('/api/persons', { data: { givenNames: 'Karl', surname: `Müller ${surname}`, sex: 'M' } })
  ).json()) as {
    id: number
  }
  await setUpImmich(api)
  await forgetImmichPhotos(api)
  await freeInImmich(api, anna.id, annaInImmich.id)
  await freeInImmich(api, anna.id, karlInImmich.id)
  expect(
    (await api.put(`/api/persons/${karl.id}/immich`, { data: { immichPersonId: karlInImmich.id } })).status(),
  ).toBe(200)
  return { anna, karl, surname }
}

test('set up Immich in Settings and test which permissions the key has', async ({ page }) => {
  await login(page)
  await page.goto('/settings/apps')
  const section = page.getByRole('region', { name: 'Immich' })
  await section.getByLabel(/^Immich address/).fill(`${immichURL()}/api/`)
  await section.getByLabel(/^API key/).fill(fakeImmichLimitedKey)
  await section.getByRole('button', { name: 'Save' }).click()
  await expect(section.getByText(/API key ending in …0002 is stored/)).toBeVisible()
  await expect(section.getByLabel(/^API key/)).toHaveValue('')
  await expect(page.locator('body')).not.toContainText(fakeImmichLimitedKey)

  await section.getByRole('button', { name: 'Test connection' }).click()
  await expect(section.getByText('Connected, but the key lacks 2 permissions:')).toBeVisible()
  await expect(section.getByRole('listitem').filter({ hasText: /^asset\.download$/ })).toHaveCount(2)
  await expectAccessible(page)

  await section.getByLabel(/^API key/).fill(fakeImmichKey)
  await section.getByRole('button', { name: 'Save' }).click()
  await expect(section.getByText(/API key ending in …0001 is stored/)).toBeVisible()
  await section.getByRole('button', { name: 'Test connection' }).click()
  await expect(section.getByText(/^Connected\. The key has every permission GoTree needs\./)).toBeVisible()
  await expect(section.getByText(/Immich v2\.5\.0/)).toBeVisible()
  await expectAccessible(page)
})

test('link a person to Immich, add photos linked or copied, and take a portrait', async ({ page }) => {
  test.setTimeout(120_000)
  await login(page)
  const { anna, karl } = await family(page, 'Immich')

  await page.goto(`/people/${anna.id}`)
  const section = page.getByRole('region', { name: 'Photos in Immich' })
  await expect(section.getByText('Not linked to a person in Immich yet.')).toBeVisible()
  await section.getByRole('button', { name: 'Link to Immich' }).click()

  const picker = page.getByRole('dialog', { name: /^Who is Anna Müller in Immich\?/ })
  const likely = picker.locator('div', { has: page.getByRole('heading', { name: 'Likely matches' }) }).last()
  await expect(likely.getByRole('button', { name: /^Anna Müller/ })).toBeVisible()
  await expect(picker.getByRole('button', { name: /Karl Müller.*linked to Karl/ })).toBeVisible()
  await expectAccessible(page)
  await likely.getByRole('button', { name: /^Anna Müller/ }).click()

  await expect(section.getByText('Linked to “Anna Müller” in Immich.')).toBeVisible()
  await expect(section.getByText('3 photos in Immich')).toBeVisible()
  await expect(section.locator('img[src*="/api/immich/assets/"]').first()).toBeVisible()
  await expectAccessible(page)

  // Linked by default: the photo stays in Immich.
  await section.getByLabel(/^Ostsee 1975\.jpg/).check()
  await expect(section.getByRole('checkbox', { name: 'Keep a copy in GoTree' })).not.toBeChecked()
  await section.getByRole('button', { name: 'Add 1 photo to this person' }).click()
  await expect(section.getByText(/^1 photo linked, with its face tags\./)).toBeVisible()
  await expect(section.getByRole('link', { name: /^Linked in GoTree\s?: Ostsee 1975\.jpg$/ })).toBeVisible()
  await expectAccessible(page)

  // A copy on request; a HEIC file becomes Immich's preview.
  await section.getByLabel(/^Garten\.heic/).check()
  await section.getByRole('checkbox', { name: 'Keep a copy in GoTree' }).check()
  await section.getByRole('button', { name: 'Add 1 photo to this person' }).click()
  await expect(section.getByText(/^1 photo copied into GoTree, with its face tags\./)).toBeVisible()
  await expect(section.getByText(/Immich's large preview was imported/)).toBeVisible()
  await expect(section.getByRole('link', { name: /^Copy in GoTree\s?: Garten\.heic$/ })).toBeVisible()

  // The linked photo is shown through GoTree with a face tag for each linked
  // person in it, and both have it.
  await section.getByRole('link', { name: /^Linked in GoTree\s?: Ostsee 1975\.jpg$/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Ostsee 1975' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Face: Anna Müller' })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Face: Karl Müller/ })).toBeVisible()
  await expect(page.getByText('From Immich').first()).toBeVisible()
  await expect(page.getByText(/^Linked from Immich: GoTree keeps only a reference/)).toBeVisible()
  const big = page.locator('img[src*="thumb?size=1024"]')
  await expect.poll(() => big.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  await expectAccessible(page)
  await page.goto(`/people/${karl.id}`)
  const karlsPhotos = page.getByRole('region', { name: 'Photos and documents' })
  await expect(karlsPhotos.getByRole('link', { name: /Ostsee 1975/ })).toBeVisible()
  await expect(karlsPhotos.getByText('Linked from Immich')).toBeVisible()

  // Turned into a copy later.
  await karlsPhotos.getByRole('link', { name: /Ostsee 1975/ }).click()
  await page.getByRole('button', { name: 'Keep a copy in GoTree' }).click()
  await expect(page.getByText(/^A copy is now kept in GoTree/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Delete file' })).toBeVisible()

  await page.goto(`/people/${anna.id}`)
  await section.getByLabel(/^Geburtstag\.jpg/).check()
  await section.getByRole('button', { name: 'Use as portrait' }).click()
  await expect(section.getByText('The face from Immich is now the portrait.')).toBeVisible()
  await expect(page.locator('header img[src*="region="]')).toBeVisible()
})

test('linked photos while Immich is down: placeholder, unlink, and the portrait stays', async ({ page }) => {
  test.setTimeout(120_000)
  await login(page)
  const api = page.request
  const { anna } = await family(page, 'ImmichDown')
  expect((await api.put(`/api/persons/${anna.id}/immich`, { data: { immichPersonId: annaInImmich.id } })).status()).toBe(
    200,
  )
  const [ostsee, , geburtstag] = fakeImmichAssets
  const added = (await (
    await api.post(`/api/persons/${anna.id}/immich/add`, { data: { assetIds: [ostsee.id] } })
  ).json()) as { results: { mediaId: number; linked: boolean }[] }
  expect(added.results[0].linked).toBe(true)
  expect(
    (await api.post(`/api/persons/${anna.id}/immich/portrait`, { data: { assetId: geburtstag.id } })).status(),
  ).toBe(200)
  const mediaId = added.results[0].mediaId
  const heirloomName = unique('Brooch', page)
  const heirloom = (await (
    await api.post('/api/heirlooms', {
      data: { name: heirloomName, kind: 'jewellery', description: '', madeDate: '', originPlaceId: null, currentLocation: '', notes: '', custody: [] },
    })
  ).json()) as { id: number }
  expect((await api.post(`/api/media/${mediaId}/links`, { data: { entityType: 'heirloom', entityId: heirloom.id } })).ok()).toBe(true)

  await immichOutage(api, true)
  try {
    await page.goto(`/people/${anna.id}`)
    const portrait = page.locator('header img[src*="region="]')
    await expect(portrait).toBeVisible()
    await expect.poll(() => portrait.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
    await expect(page.getByRole('region', { name: 'Photos in Immich' }).getByText(/Immich reported an error/)).toBeVisible()
    await expect(page.getByRole('heading', { level: 1, name: /Anna Müller/ })).toBeVisible()

    // The heirloom list and the face tags show the placeholder too, never a broken image.
    await page.goto(`/heirlooms`)
    const item = page.getByRole('link', { name: new RegExp(heirloomName) })
    await expect(item.getByTitle('Not available in Immich right now')).toBeVisible()
    await expect(item.locator('img')).toHaveCount(0)

    await page.goto(`/media/${mediaId}`)
    await expect(page.getByText('Not available in Immich right now').first()).toBeVisible()
    await expect(page.locator('img[src*="region="]')).toHaveCount(0)
    await expect(page.getByTitle('Not available in Immich right now').first()).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Unlink photo' }).last().click()
    const dialog = page.getByRole('dialog', { name: 'Unlink photo' })
    await expect(dialog.getByText(/Nothing is deleted in Immich\./)).toBeVisible()
    await dialog.getByRole('button', { name: 'Unlink photo' }).click()
    await expect(dialog).toBeHidden()
    expect((await api.get(`/api/media/${mediaId}`)).status()).toBe(404)
  } finally {
    await immichOutage(api, false)
  }
})

test('the share view never shows Immich', async ({ page }) => {
  await login(page)
  const { anna } = await family(page, 'ImmichShare')
  await page.request.put(`/api/persons/${anna.id}/immich`, { data: { immichPersonId: annaInImmich.id } })
  const link = (await (
    await page.request.post('/api/share-links', {
      data: { label: 'Cousins', scope: 'tree', privacy: 'living_names', expiresOn: '' },
    })
  ).json()) as { token: string }
  for (const path of [
    `/api/share/${link.token}/persons/${anna.id}/immich/assets`,
    `/api/share/${link.token}/immich/settings`,
  ]) {
    expect((await page.request.get(path)).status()).toBe(404)
  }
  const shared = await (await page.request.get(`/api/share/${link.token}/persons/${anna.id}`)).text()
  expect(shared.toLowerCase()).not.toContain('immich')
})

test('a share link shows a portrait linked from Immich through GoTree', async ({ page, browser }) => {
  test.setTimeout(120_000)
  await login(page)
  const api = page.request
  const { anna } = await family(page, 'ImmichSharePortrait')
  // Shown in full, with a portrait, only once she has died.
  await api.post('/api/events', { data: { personId: anna.id, type: 'DEAT', date: '2 JAN 2020' } })
  await api.put(`/api/persons/${anna.id}/immich`, { data: { immichPersonId: annaInImmich.id } })
  const [ostsee] = fakeImmichAssets
  const added = (await (
    await api.post(`/api/persons/${anna.id}/immich/add`, { data: { assetIds: [ostsee.id] } })
  ).json()) as { results: { mediaId: number }[] }
  expect(
    (await api.put(`/api/persons/${anna.id}/portrait`, { data: { mediaId: added.results[0].mediaId } })).status(),
  ).toBe(200)
  const link = (await (
    await api.post('/api/share-links', {
      data: { label: 'Cousins', scope: 'descendants', rootPersonId: anna.id, privacy: 'living_names', expiresOn: '' },
    })
  ).json()) as { token: string }

  const origin = new URL(page.url()).origin
  const visitor = await browser.newContext({ baseURL: origin, locale: 'en-US' })
  const share = await visitor.newPage()
  const immichRequests: string[] = []
  share.on('request', (r) => {
    if (r.url().startsWith(immichURL())) immichRequests.push(r.url())
  })
  await share.goto(`/share/${link.token}/tree?root=${anna.id}&mode=chart`)
  const avatar = share.locator(`img[src="/api/share/${link.token}/persons/${anna.id}/portrait?size=128"]`)
  await expect(avatar).toBeVisible()
  await expect.poll(() => avatar.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
  expect(await share.content()).not.toContain(immichURL())
  expect(immichRequests).toEqual([])
  expect((await share.request.get(`/api/media/${added.results[0].mediaId}/thumb`)).status()).toBe(401)
  await visitor.close()
})

for (const { palette, mode } of [
  { palette: 'forest', mode: 'light' },
  { palette: 'forest', mode: 'dark' },
  { palette: 'paper', mode: 'light' },
  { palette: 'paper', mode: 'dark' },
] as const) {
  test(`the Immich pages pass the checks in ${palette} ${mode}`, async ({ page }) => {
    test.setTimeout(120_000)
    await page.addInitScript(
      ([p, m]) => {
        localStorage.setItem('gotree-palette', p)
        localStorage.setItem('gotree-theme', m)
      },
      [palette, mode],
    )
    await login(page)
    const { anna } = await family(page, `Imm${palette}${mode}`)
    await page.request.put(`/api/persons/${anna.id}/immich`, { data: { immichPersonId: annaInImmich.id } })

    await page.goto('/settings/apps')
    await expect(page.getByRole('region', { name: 'Immich' }).getByText(/API key ending in/)).toBeVisible()
    await expectAccessible(page)

    await page.goto(`/people/${anna.id}`)
    const section = page.getByRole('region', { name: 'Photos in Immich' })
    await expect(section.getByText('3 photos in Immich')).toBeVisible()
    await section.getByLabel(/^Ostsee 1975\.jpg/).check()
    await page.waitForLoadState('networkidle')
    await expectAccessible(page)

    await section.getByRole('button', { name: 'Change link' }).click()
    const picker = page.getByRole('dialog', { name: /^Who is Anna Müller in Immich\?/ })
    await expect(picker.getByRole('button', { name: /Greta Schmidt/ })).toBeVisible()
    await expectAccessible(page)
  })
}

test.describe('in German', () => {
  test.use({ locale: 'de-DE' })

  test('the Immich pages pass the checks in German', async ({ page }) => {
    test.setTimeout(120_000)
    await page.goto('/')
    await page.getByLabel('Benutzername').fill('admin')
    await page.getByLabel('Passwort').fill('e2e correct horse')
    await page.getByRole('button', { name: 'Anmelden' }).click()
    await expect(page.getByRole('navigation', { name: 'Hauptnavigation' })).toBeVisible()
    const { anna } = await family(page, 'ImmDe')
    await page.request.put(`/api/persons/${anna.id}/immich`, { data: { immichPersonId: annaInImmich.id } })

    await page.goto('/settings/apps')
    const settings = page.getByRole('region', { name: 'Immich' })
    await expect(settings.getByText(/API-Schlüssel mit der Endung …0001/)).toBeVisible()
    await settings.getByRole('button', { name: 'Verbindung testen' }).click()
    await expect(settings.getByText(/^Verbunden\./)).toBeVisible()
    await expectAccessible(page)

    await page.goto(`/people/${anna.id}`)
    const section = page.getByRole('region', { name: 'Fotos in Immich' })
    await expect(section.getByText('3 Fotos in Immich')).toBeVisible()
    await section.getByLabel(/^Ostsee 1975\.jpg/).check()
    await expect(section.getByRole('button', { name: '1 Foto zu dieser Person hinzufügen' })).toBeEnabled()
    await expect(section.getByRole('checkbox', { name: 'Kopie in GoTree behalten' })).toBeVisible()
    await page.waitForLoadState('networkidle')
    await expectAccessible(page)

    await section.getByRole('button', { name: 'Verknüpfung ändern' }).click()
    const picker = page.getByRole('dialog', { name: /^Wer ist Anna Müller in Immich\?/ })
    await expect(
      picker
        .getByRole('heading', { name: 'Personen in Immich' })
        .or(picker.getByRole('heading', { name: 'Alle anderen' })),
    ).toBeVisible()
    await expectAccessible(page)
  })
})
