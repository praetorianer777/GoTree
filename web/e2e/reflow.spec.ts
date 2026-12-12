import { expect, test } from '@playwright/test'
import { login, reflowProblems, unique } from './helpers'

// 320 CSS px is what WCAG 1.4.10 asks for, and what 1280 px at 400 % zoom gives.
test.use({ viewport: { width: 320, height: 640 } })

test('the main pages reflow at 320 px without scrolling sideways', async ({ page }) => {
  await login(page)
  const surname = unique('Reflowwithaverylongsurname', page)
  const api = page.request
  const note =
    'A long note about the family that runs on for a while, so that it has to wrap at narrow widths. '.repeat(4)
  const anna = await (
    await api.post('/api/persons', { data: { givenNames: 'Anna Maria Theresia', surname, sex: 'F', notes: note } })
  ).json()
  await api.post('/api/events', { data: { personId: anna.id, type: 'BIRT', date: '12 MAR 1890' } })
  await api.post(`/api/persons/${anna.id}/relatives`, {
    data: { relation: 'parent', person: { givenNames: 'Hans', surname, sex: 'M' } },
  })
  const source = await (
    await api.post('/api/sources', {
      data: {
        title: `Parish register of ${surname}`,
        author: '',
        publication: '',
        callNumber: '',
        repositoryId: null,
        notes: note,
      },
    })
  ).json()
  const heirloom = await (
    await api.post('/api/heirlooms', {
      data: {
        name: `Pocket watch of ${surname}`,
        kind: 'jewellery',
        description: note,
        madeDate: '',
        originPlaceId: null,
        currentLocation: '',
        notes: note,
        custody: [{ personId: anna.id, fromDate: '1910', toDate: '', how: 'inherited', notes: '' }],
      },
    })
  ).json()
  const story = await (
    await api.post('/api/stories', {
      data: {
        title: `The long winter of ${surname}`,
        text: note,
        date: '1910',
        placeId: null,
        kind: 'memory',
        mood: '',
        authorId: null,
        privacy: 'family',
        links: [{ entityType: 'person', entityId: anna.id }],
      },
    })
  ).json()

  const paths = [
    '/',
    '/people',
    `/people/${anna.id}`,
    `/tree?root=${anna.id}`,
    `/tree?root=${anna.id}&mode=list`,
    '/chart',
    '/stats',
    '/map',
    '/sources',
    `/sources/${source.id}`,
    '/stories',
    `/stories/${story.id}`,
    '/heirlooms',
    `/heirlooms/${heirloom.id}`,
    '/media',
    '/relationship',
    '/quality',
    '/research',
    '/transcribe',
    '/transcribe/new',
    '/sharing',
    '/import-export',
    '/settings',
  ]
  for (const path of paths) {
    await test.step(path, async () => {
      await page.goto(path)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      await page.waitForLoadState('networkidle')
      const problems = await reflowProblems(page)
      expect.soft(problems, `${path}\n${problems.join('\n')}`).toEqual([])
    })
  }
})
