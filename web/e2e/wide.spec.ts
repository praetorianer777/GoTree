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
