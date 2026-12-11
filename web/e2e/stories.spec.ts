import { expect, test } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

test('tell a story about a marriage and share it', async ({ page, browser }) => {
  await login(page)
  const surname = unique('Story', page)
  const anna = await (await page.request.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })).json()
  const paul = await (await page.request.post('/api/persons', { data: { givenNames: 'Paul', surname, sex: 'M' } })).json()
  for (const p of [anna, paul]) {
    await page.request.post('/api/events', { data: { personId: p.id, type: 'DEAT', date: '2001' } })
  }
  const family = await (await page.request.post('/api/families', { data: { partner1Id: paul.id, partner2Id: anna.id } })).json()
  await page.request.post('/api/events', { data: { familyId: family.id, type: 'MARR', date: '12 JUN 1950' } })

  await page.goto(`/people/${anna.id}`)
  const section = page.getByRole('region', { name: 'Stories' })
  await section.getByRole('button', { name: '+ New story' }).click()
  const dialog = page.getByRole('dialog', { name: 'New story' })
  await dialog.getByLabel('Title').fill(`Wedding ${surname}`)
  await dialog.getByLabel('Story', { exact: true }).fill('It **rained** all day.\n\n- cake\n- dancing')
  await dialog.getByLabel('When').fill('12 jun 1950')
  await dialog.getByLabel('Kind').selectOption('diary')
  await dialog.getByLabel('Mood').selectOption('positive')
  await expect(dialog.getByText(`Anna ${surname}`, { exact: true })).toBeVisible()
  await dialog.getByRole('searchbox', { name: 'Find a person' }).fill(`Paul ${surname}`)
  await dialog.getByRole('button', { name: new RegExp(`^Paul ${surname}`) }).click()
  await dialog.getByLabel('Link to').selectOption({ label: `Marriage of Paul ${surname} and Anna ${surname}, 12 JUN 1950` })
  await dialog.getByRole('button', { name: '+ Add link' }).click()
  await expectAccessible(page)
  await dialog.getByRole('button', { name: /^Save/ }).click()
  await expect(dialog).toBeHidden()

  await section.getByRole('link', { name: new RegExp(`Wedding ${surname}`) }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Wedding ${surname}` })).toBeVisible()
  await expect(page.getByText('Diary entry · 12 JUN 1950 · Happy')).toBeVisible()
  await expect(page.getByText('rained', { exact: true })).toHaveJSProperty('tagName', 'STRONG')
  const about = page.getByRole('region', { name: 'Who it is about' })
  await expect(about.getByRole('listitem')).toHaveCount(2)
  await expectAccessible(page)
  const storyId = page.url().split('/').pop()

  await page.goto('/stories')
  await page.getByLabel('Mood').selectOption('positive')
  await expect(page.getByRole('link', { name: new RegExp(`Wedding ${surname}`) })).toBeVisible()

  const link = await (
    await page.request.post('/api/share-links', { data: { label: surname, scope: 'tree', privacy: 'deceased', expiresOn: '' } })
  ).json()
  const context = await browser.newContext({ viewport: page.viewportSize() ?? undefined })
  const visitor = await context.newPage()
  await visitor.goto(`/share/${link.token}/people/${paul.id}`)
  await visitor.getByRole('link', { name: new RegExp(`Wedding ${surname}`) }).click()
  await expect(visitor).toHaveURL(new RegExp(`/share/${link.token}/stories/${storyId}$`))
  await expect(visitor.getByRole('heading', { level: 1, name: `Wedding ${surname}` })).toBeVisible()
  await expectAccessible(visitor)
  await context.close()

  const ged = await (await page.request.get('/api/export/gedcom?version=7.0&privacy=all&format=ged')).text()
  expect(ged).toContain(`1 TITL Wedding ${surname}`)
  expect(ged).toContain('2 _STORY @T')
})
