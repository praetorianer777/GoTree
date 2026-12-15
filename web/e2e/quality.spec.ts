import { expect, test } from '@playwright/test'
import { expectAccessible, login, unique } from './helpers'

test('find contradictions, tidy dates and name a relationship', async ({ page }) => {
  await login(page)
  const surname = unique('Quality', page)
  const api = page.request

  const anna = await (await api.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F' } })).json()
  const sister = await (
    await api.post(`/api/persons/${anna.id}/relatives`, {
      data: { relation: 'sibling', person: { givenNames: 'Berta', surname, sex: 'F' } },
    })
  ).json()
  const nephew = await (
    await api.post(`/api/persons/${sister.person.id}/relatives`, {
      data: { relation: 'child', person: { givenNames: 'Carl', surname, sex: 'M' } },
    })
  ).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '1900' } })
  await api.post('/api/events', { data: { personId: anna.id, type: 'DEAT', date: '1890' } })
  await api.post('/api/events', { data: { personId: anna.id, type: 'RESI', date: 'ca. 1895' } })

  // The person page shows its own problems.
  await page.goto(`/people/${anna.id}`)
  const problems = page.getByRole('region', { name: 'Possible problems' })
  await expect(problems.getByText(`Anna ${surname} was born after they died.`, { exact: true })).toBeVisible()
  await expectAccessible(page)

  // The data quality page offers the loose date in GEDCOM form; only this
  // test's row is rewritten.
  await page.goto('/')
  await page.getByRole('link', { name: 'Data quality' }).last().click()
  await expect(page.getByRole('heading', { level: 1, name: 'Data quality' })).toBeVisible()
  await expect(page.getByText(`Anna ${surname} was born after they died.`, { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Select none' }).click()
  const unreadable = page.getByText(`Anna ${surname}’s Residence has a date GoTree cannot read.`, { exact: true })
  await expect(unreadable).toBeVisible()
  const row = page.getByRole('listitem').filter({ hasText: `Anna ${surname}` }).filter({ hasText: 'ca. 1895' })
  await row.getByRole('checkbox', { name: 'ca. 1895 becomes ABT 1895' }).check()
  await expectAccessible(page)
  await page.getByRole('button', { name: 'Rewrite 1 date' }).click()
  await expect(page.getByText('1 date rewritten.')).toBeVisible()
  await expect(row).toBeHidden()
  await expect(unreadable).toBeHidden()

  // From Carl's page to the calculator, then pick Anna.
  await page.goto(`/people/${nephew.person.id}`)
  await page.getByRole('link', { name: 'Relationship to…' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'How are they related?' })).toBeVisible()
  await page.getByRole('searchbox', { name: 'Second person' }).fill(`Anna ${surname}`)
  await page.getByRole('button', { name: new RegExp(`^Anna ${surname}`) }).click()
  await expect(page.getByText(`Anna ${surname} is Carl ${surname}’s aunt.`)).toBeVisible()
  const path = page.getByRole('region', { name: 'How they are connected' })
  await expect(path.getByRole('listitem')).toHaveCount(4)
  await expect(path.getByText('unknown parents', { exact: true })).toBeVisible()
  await expectAccessible(page)

  await page.getByRole('button', { name: /Swap/ }).click()
  await expect(page.getByText(`Carl ${surname} is Anna ${surname}’s nephew.`)).toBeVisible()
})

test('list missing information and make a research task from a gap', async ({ page }) => {
  await login(page)
  // Sorted by name, so this test's people come first in the shared database.
  const surname = unique('Aaagap', page)
  const api = page.request
  const anna = await (await api.post('/api/persons', { data: { givenNames: 'Anna', surname, sex: 'F', isLiving: false } })).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '1850' } })
  await api.post(`/api/persons/${anna.id}/relatives`, {
    data: { relation: 'child', person: { givenNames: 'Bruno', surname } },
  })

  await page.goto('/quality')
  const tabs = page.getByRole('navigation', { name: 'Data quality sections' })
  await tabs.getByRole('link', { name: 'Missing information' }).click()
  await expect(page).toHaveURL('/quality/missing')
  await expect(tabs.getByRole('link', { name: 'Missing information' })).toBeFocused()
  await expect(page.getByRole('heading', { level: 1, name: 'Data quality' })).toBeVisible()

  const list = page.getByRole('list', { name: 'Everything' })
  const annaRow = list.getByRole('listitem').filter({ has: page.getByRole('link', { name: `Anna ${surname}`, exact: true }) })
  await expect(annaRow).toContainText('No birthplace · No parents · No death or burial · Birth without a source · No photo')
  const brunoRow = list.getByRole('listitem').filter({ has: page.getByRole('link', { name: `Bruno ${surname}`, exact: true }) })
  await expect(brunoRow).toContainText('Sex unknown · No birth date · No birthplace · No photo')
  await expectAccessible(page)

  // The filter is a radio group: arrow keys move through the kinds.
  const all = page.getByRole('radio', { name: /^Everything \d+$/ })
  await all.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('radio', { name: /^Sex unknown \d+$/ })).toBeChecked()
  await expect(page).toHaveURL('/quality/missing?kind=sex')

  await page.getByRole('radio', { name: /^No death or burial \d+$/ }).check()
  const deaths = page.getByRole('list', { name: 'No death or burial' })
  await expect(deaths.getByRole('link', { name: `Bruno ${surname}`, exact: true })).toBeHidden()
  const row = deaths.getByRole('listitem').filter({ has: page.getByRole('link', { name: `Anna ${surname}`, exact: true }) })
  await row.getByRole('button', { name: new RegExp(`^Make a task\\s?: Find a record of Anna ${surname}’s death or burial$`) }).click()
  await expect(row.getByRole('link', { name: /Task created/ })).toBeVisible()
  await expectAccessible(page)

  // The same gap is no longer suggested on the person's page.
  await row.getByRole('link', { name: `Anna ${surname}`, exact: true }).click()
  await expect(page).toHaveURL(`/people/${anna.id}`)
  const research = page.getByRole('region', { name: 'Research' })
  await expect(research.getByRole('region', { name: 'To do' }).getByText(`Find a record of Anna ${surname}’s death or burial`)).toBeVisible()
  const worth = research.getByRole('region', { name: 'Worth researching' }).getByRole('listitem')
  await expect(worth).toHaveCount(1)
  await expect(worth).toContainText(`Find a source for Anna ${surname}’s birth`)
})
