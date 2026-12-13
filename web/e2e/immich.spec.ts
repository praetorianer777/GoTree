import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { fakeImmichKey, fakeImmichLimitedKey, fakeImmichPeople } from './fake-immich'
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
  await freeInImmich(api, anna.id, annaInImmich.id)
  await freeInImmich(api, anna.id, karlInImmich.id)
  expect(
    (await api.put(`/api/persons/${karl.id}/immich`, { data: { immichPersonId: karlInImmich.id } })).status(),
  ).toBe(200)
  return { anna, karl, surname }
}

test('set up Immich in Settings and test which permissions the key has', async ({ page }) => {
  await login(page)
  await page.goto('/settings')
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

test('link a person to Immich, import photos with their faces and take a portrait', async ({ page }) => {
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

  await section.getByLabel(/^Ostsee 1975\.jpg/).check()
  await section.getByLabel(/^Garten\.heic/).check()
  await section.getByRole('button', { name: 'Import 2 photos' }).click()
  await expect(section.getByText(/^2 photos imported, with their face tags\./)).toBeVisible()
  await expect(section.getByText(/Immich's large preview was imported/)).toBeVisible()
  await expect(section.getByRole('link', { name: /^Already imported\s?: Ostsee 1975\.jpg$/ })).toBeVisible()
  await expectAccessible(page)

  // The photo got a face tag for each linked person in it, and both have it.
  await section.getByRole('link', { name: /^Already imported\s?: Ostsee 1975\.jpg$/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Ostsee 1975' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Face: Anna Müller' })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Face: Karl Müller/ })).toBeVisible()
  await expect(page.getByText('From Immich').first()).toBeVisible()
  await expectAccessible(page)
  await page.goto(`/people/${karl.id}`)
  await expect(
    page.getByRole('region', { name: 'Photos and documents' }).getByRole('link', { name: 'Ostsee 1975' }),
  ).toBeVisible()

  await page.goto(`/people/${anna.id}`)
  await section.getByLabel(/^Geburtstag\.jpg/).check()
  await section.getByRole('button', { name: 'Use as portrait' }).click()
  await expect(section.getByText('The face from Immich is now the portrait.')).toBeVisible()
  await expect(page.locator('header img[src*="region="]')).toBeVisible()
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

    await page.goto('/settings')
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

    await page.goto('/settings')
    const settings = page.getByRole('region', { name: 'Immich' })
    await expect(settings.getByText(/API-Schlüssel mit der Endung …0001/)).toBeVisible()
    await settings.getByRole('button', { name: 'Verbindung testen' }).click()
    await expect(settings.getByText(/^Verbunden\./)).toBeVisible()
    await expectAccessible(page)

    await page.goto(`/people/${anna.id}`)
    const section = page.getByRole('region', { name: 'Fotos in Immich' })
    await expect(section.getByText('3 Fotos in Immich')).toBeVisible()
    await section.getByLabel(/^Ostsee 1975\.jpg/).check()
    await expect(section.getByRole('button', { name: '1 Foto übernehmen' })).toBeEnabled()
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
