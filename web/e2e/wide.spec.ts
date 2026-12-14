import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

async function personWithFamily(page: Page) {
  const surname = unique('Wide', page)
  const api = page.request
  const anna = await (await api.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '12 MAR 1890' } })
  await api.post(`/api/persons/${anna.id}/relatives`, {
    data: { relation: 'parent', person: { givenNames: 'Hans', surname, sex: 'M' } },
  })
  return { id: anna.id as number, surname }
}

async function boxes(page: Page, ...names: string[]) {
  return Promise.all(names.map(async (name) => (await page.getByRole('region', { name }).boundingBox())!))
}

test('the person page puts facts and media side by side from 1280 px and stacks them on a phone', async ({ page }, testInfo) => {
  await login(page)
  const { id } = await personWithFamily(page)
  await page.goto(`/people/${id}`)
  const [events, family, media, stories] = await boxes(
    page,
    'Life events',
    'Parents and siblings',
    'Photos and documents',
    'Stories',
  )

  if (testInfo.project.name === 'mobile') {
    expect(media.x).toBe(events.x)
    expect(media.y).toBeGreaterThan(family.y)
    return
  }
  expect(media.x).toBeGreaterThan(events.x + events.width)
  expect(Math.abs(media.y - events.y)).toBeLessThan(8)
  expect(stories.x).toBe(media.x)
  expect(family.x).toBe(events.x)
})

test.describe('at 1920 px', () => {
  test.use({ viewport: { width: 1920, height: 1080 } })

  test('list pages flow into columns and text keeps its measure', async ({ page }, testInfo) => {
    test.skip(testInfo.project.name === 'mobile', 'a phone is never this wide')
    await login(page)
    const { id, surname } = await personWithFamily(page)

    await page.goto(`/people/${id}`)
    await expect(page.getByRole('region', { name: 'Photos and documents' })).toBeVisible()
    await expectAccessible(page)

    await page.goto(`/people?q=${surname}`)
    const rows = page.getByRole('list').filter({ has: page.getByRole('link', { name: new RegExp(surname) }) })
    const [first, second] = await Promise.all([
      rows.getByRole('listitem').nth(0).boundingBox(),
      rows.getByRole('listitem').nth(1).boundingBox(),
    ])
    expect(Math.abs(first!.y - second!.y)).toBeLessThan(2)
    expect(second!.x).toBeGreaterThan(first!.x)
    await expectAccessible(page)
  })
})

/** The page container's margins inside main's content box, in CSS px. */
async function margins(page: Page) {
  const container = page.locator('main [data-page]')
  await expect(container).toBeVisible()
  return container.evaluate((el) => {
    const main = el.closest('main')!
    const style = getComputedStyle(main)
    const box = main.getBoundingClientRect()
    const inner = el.getBoundingClientRect()
    return {
      left: inner.left - (box.left + Number.parseFloat(style.paddingLeft)),
      right: box.right - Number.parseFloat(style.paddingRight) - inner.right,
    }
  })
}

async function seedPages(page: Page) {
  const { id, surname } = await personWithFamily(page)
  const api = page.request
  const post = async (url: string, data: object) => (await (await api.post(url, { data })).json()).id as number
  const source = await post('/api/sources', {
    title: `Register of ${surname}`,
    author: '',
    publication: '',
    callNumber: '',
    repositoryId: null,
    notes: '',
  })
  const story = await post('/api/stories', {
    title: `A winter of ${surname}`,
    text: 'Snow.',
    date: '1910',
    placeId: null,
    kind: 'memory',
    mood: '',
    authorId: null,
    privacy: 'family',
    links: [{ entityType: 'person', entityId: id }],
  })
  const heirloom = await post('/api/heirlooms', {
    name: `Watch of ${surname}`,
    kind: 'jewellery',
    description: '',
    madeDate: '',
    originPlaceId: null,
    currentLocation: '',
    notes: '',
    custody: [],
  })
  const photo = readFileSync(fileURLToPath(new URL('./fixtures/family-photo.jpg', import.meta.url)))
  const media = (await (
    await api.post('/api/media', {
      multipart: { file: { name: 'wide.jpg', mimeType: 'image/jpeg', buffer: Buffer.concat([photo, Buffer.from(surname)]) } },
    })
  ).json()) as { id: number }
  return { id, surname, source, story, heirloom, media: media.id }
}

test.describe('at 2560 px', () => {
  test.use({ viewport: { width: 2560, height: 1440 } })

  test('every page sits centred in the main area', async ({ page }, testInfo) => {
    test.skip(testInfo.project.name === 'mobile', 'a phone is never this wide')
    await login(page)
    const s = await seedPages(page)
    const paths = [
      '/',
      '/people',
      `/people/${s.id}`,
      `/tree?root=${s.id}`,
      `/chart?root=${s.id}`,
      '/stats',
      '/map',
      '/sources',
      `/sources/${s.source}`,
      '/stories',
      `/stories/${s.story}`,
      '/heirlooms',
      `/heirlooms/${s.heirloom}`,
      '/media',
      `/media/${s.media}`,
      '/relationship',
      '/quality',
      '/research',
      '/transcribe',
      '/transcribe/new',
      '/sharing',
      '/import-export',
      '/settings',
      '/no-such-page',
    ]
    for (const path of paths) {
      await page.goto(path)
      const { left, right } = await margins(page)
      expect.soft(Math.abs(left - right), `${path}: ${left} px left, ${right} px right`).toBeLessThan(3)
    }

    // The person page keeps its cap, so it is centred with room either side.
    await page.goto(`/people/${s.id}`)
    expect((await margins(page)).left).toBeGreaterThan(100)

    // The people list grows to four columns.
    await page.goto(`/people?q=${s.surname}`)
    const rows = page.getByRole('list').filter({ has: page.getByRole('link', { name: new RegExp(s.surname) }) })
    await expect(rows.getByRole('listitem')).toHaveCount(2)
    const columns = await rows.evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(' ').length)
    expect(columns).toBe(4)

    // With no person open, the tree canvas takes the whole width.
    await page.goto(`/tree?root=${s.id}`)
    const canvas = (await page.locator('.react-flow').boundingBox())!
    const container = (await page.locator('main [data-page]').boundingBox())!
    expect(Math.abs(canvas.x + canvas.width - (container.x + container.width))).toBeLessThan(2)
  })
})

test('on a phone the page container spans the main area', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile', 'checks the phone layout')
  await login(page)
  const { id } = await personWithFamily(page)
  for (const path of ['/', '/people', `/people/${id}`, '/settings']) {
    await page.goto(path)
    const { left, right } = await margins(page)
    expect(left).toBe(0)
    expect(right).toBe(0)
  }
})
