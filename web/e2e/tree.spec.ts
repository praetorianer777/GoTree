import { expect, test, type Page } from '@playwright/test'
import { chooseTheme, expectAccessible, login, unique } from './helpers'

/** Builds Paul with parents, a sibling, a partner and a child through the API. */
async function family(page: Page) {
  const surname = unique('Tree', page)
  const api = page.request
  const create = async (givenNames: string, sex: string) =>
    (await (await api.post('/api/persons', { data: { givenNames, surname, sex } })).json()) as { id: number }
  const relative = async (id: number, relation: string, givenNames: string, sex: string) => {
    const res = await api.post(`/api/persons/${id}/relatives`, {
      data: { relation, person: { givenNames, surname, sex } },
    })
    expect(res.ok()).toBe(true)
    return ((await res.json()) as { person: { id: number } }).person.id
  }
  const paul = await create('Paul', 'M')
  const hans = await relative(paul.id, 'parent', 'Hans', 'M')
  await relative(paul.id, 'parent', 'Maria', 'F')
  await relative(paul.id, 'sibling', 'Lena', 'F')
  await relative(hans, 'parent', 'Karl', 'M')
  await relative(paul.id, 'partner', 'Eva', 'F')
  await relative(paul.id, 'child', 'Mia', 'F')
  return { surname, paul: paul.id, hans }
}

test('pedigree chart: keyboard navigation, selection and centering', async ({ page }) => {
  await login(page)
  const { surname, paul, hans } = await family(page)

  await page.goto(`/tree?root=${paul}&view=pedigree&gen=3`)
  const chart = page.getByRole('group', { name: 'Family tree chart' })
  const paulCard = chart.getByRole('button', { name: new RegExp(`^♂?Paul ${surname}`) })
  await expect(paulCard).toBeVisible()
  await expect(chart.getByRole('button', { name: new RegExp(`Karl ${surname}`) })).toBeVisible()
  await expect(page.getByText('4 people shown.')).toBeVisible()
  await expectAccessible(page)

  // One tab stop in the chart; arrow up goes to a parent.
  await paulCard.focus()
  await page.keyboard.press('ArrowUp')
  const focused = page.locator(':focus')
  await expect(focused).toHaveAttribute('data-tree-person', /.+/)
  await expect(focused).not.toHaveAttribute('data-tree-person', String(paul))
  await page.keyboard.press('Enter')
  const panel = page.getByRole('region', { name: /(Hans|Maria) / })
  await expect(panel).toBeVisible()

  // Centering on Hans shows his ancestors and moves the root.
  await page.goto(`/tree?root=${paul}&view=pedigree&gen=3&sel=${hans}`)
  await page
    .getByRole('region', { name: `Hans ${surname}` })
    .getByRole('button', { name: 'Center tree here' })
    .click()
  await expect(page).toHaveURL(new RegExp(`root=${hans}`))
  await expect(page.getByRole('heading', { level: 1, name: `Tree of Hans ${surname}` })).toBeVisible()
})

test('family group and list view', async ({ page }) => {
  await login(page)
  const { surname, paul } = await family(page)

  await page.goto(`/tree?root=${paul}&view=family`)
  const chart = page.getByRole('group', { name: 'Family tree chart' })
  for (const name of ['Hans', 'Maria', 'Lena', 'Eva', 'Mia']) {
    await expect(chart.getByRole('button', { name: new RegExp(`${name} ${surname}`) })).toBeVisible()
  }
  await expect(chart.getByRole('button', { name: new RegExp(`Karl ${surname}`) })).toHaveCount(0)

  await page.getByText('List', { exact: true }).click()
  await expect(page).toHaveURL(/mode=list/)
  await expect(
    page.getByRole('region', { name: 'Siblings' }).getByRole('link', { name: `Lena ${surname}` }),
  ).toBeVisible()
  await expect(
    page.getByRole('list', { name: `Children of Paul ${surname}` }).getByRole('link', { name: `Mia ${surname}` }),
  ).toBeVisible()
  await expectAccessible(page)
})

test('add a relative from the chart', async ({ page }) => {
  await login(page)
  const { surname, paul } = await family(page)
  await page.goto(`/tree?root=${paul}&view=descendants&gen=2&sel=${paul}`)
  const panel = page.getByRole('region', { name: `Paul ${surname}` })
  await panel.getByRole('button', { name: '+ Child' }).click()
  const dialog = page.getByRole('dialog', { name: `Add a child of Paul ${surname}` })
  await dialog.getByLabel('Given names').fill('Tom')
  await dialog.getByRole('button', { name: /^Add/ }).click()
  await expect(dialog).toBeHidden()
  await expect(
    page.getByRole('group', { name: 'Family tree chart' }).getByRole('button', { name: new RegExp(`Tom ${surname}`) }),
  ).toBeVisible()
})

test('lineage style in the light and dark themes', async ({ page }) => {
  await login(page)
  const { surname, paul } = await family(page)

  await page.goto(`/tree?root=${paul}&view=hourglass&gen=2`)
  await page.getByText('Lineage', { exact: true }).click()
  const chart = page.getByRole('group', { name: 'Family tree chart' })
  await expect(chart.getByRole('button', { name: new RegExp(`^Hans ${surname} Father`) })).toBeVisible()
  await expect(chart.getByRole('button', { name: new RegExp(`^Mia ${surname} Daughter`) })).toBeVisible()
  await expect(chart.getByText('Generation I · Grandparents')).toBeVisible()
  await expect(chart.getByText('A generational lineage')).toBeVisible()
  await expectAccessible(page)

  // Arrow keys and selection work as in the classic style.
  const paulCard = chart.getByRole('button', { name: new RegExp(`^Paul ${surname} Center of the tree`) })
  await paulCard.focus()
  await page.keyboard.press('ArrowUp')
  await expect(page.locator(':focus')).not.toHaveAttribute('data-tree-person', String(paul))
  await page.keyboard.press('Enter')
  await expect(page.getByRole('region', { name: /(Hans|Maria) / })).toBeVisible()

  await page.reload()
  await expect(page.getByRole('radio', { name: 'Lineage' })).toBeChecked()
  await chooseTheme(page, 'Dark')
  await expect(page.locator('html')).toHaveClass(/dark/)
  await expect(chart.getByRole('button', { name: new RegExp(`^Hans ${surname} Father`) })).toBeVisible()
  await expectAccessible(page)

  await chooseTheme(page, 'Light')
  await page.getByText('Classic', { exact: true }).click()
  await expect(page.getByRole('radio', { name: 'Classic' })).toBeChecked()
  await expect(chart.getByText('Generation I · Grandparents')).toBeHidden()
  await expect(chart.getByRole('button', { name: new RegExp(`^Hans ${surname}`) })).toBeVisible()
})

test('find a person from inside the chart, in both styles', async ({ page }) => {
  await login(page)
  const { surname, paul, hans } = await family(page)

  await page.goto(`/tree?root=${paul}&view=pedigree&gen=1`)
  const chart = page.getByRole('group', { name: 'Family tree chart' })
  await expect(chart.getByRole('button', { name: new RegExp(`^♂?Paul ${surname}`) })).toBeVisible()

  // "/" focuses the box; the people in the chart come first, the rest of the tree after them.
  await page.keyboard.press('/')
  const box = chart.getByRole('combobox', { name: 'Find a person in the chart' })
  await expect(box).toBeFocused()
  await box.fill(surname)
  const list = chart.getByRole('listbox', { name: 'People found' })
  const inChart = list.getByRole('group', { name: 'In the chart' })
  const elsewhere = list.getByRole('group', { name: 'Elsewhere in the tree' })
  await expect(inChart.getByRole('option')).toHaveCount(3)
  await expect(elsewhere.getByRole('option', { name: `Mia ${surname}` })).toBeVisible()
  await expect(elsewhere.getByRole('option', { name: `Hans ${surname}` })).toHaveCount(0)
  await expectAccessible(page)

  await box.fill(`hans ${surname}`)
  await expect(inChart.getByRole('option')).toHaveCount(1)
  await box.press('ArrowDown')
  await box.press('Enter')
  await expect(page).toHaveURL(new RegExp(`sel=${hans}`))
  await expect(chart.getByRole('button', { name: new RegExp(`^♂?Hans ${surname}`) })).toHaveAttribute(
    'aria-pressed',
    'true',
  )
  await expect(page.getByRole('region', { name: `Hans ${surname}` })).toBeVisible()
  await expect(box).toHaveValue('')

  // Escape clears the box and goes back to the chart.
  await page.keyboard.press('/')
  await box.fill('Lena')
  await box.press('Escape')
  await expect(box).toHaveValue('')
  await expect(page.locator(':focus')).toHaveAttribute('data-tree-person', /.+/)

  // Someone outside the chart becomes the center person.
  await page.getByText('Lineage', { exact: true }).click()
  await box.click()
  await box.fill(`Mia ${surname}`)
  await elsewhere.getByRole('option', { name: `Mia ${surname}` }).click()
  await expect(page.getByRole('heading', { level: 1, name: `Tree of Mia ${surname}` })).toBeVisible()
  await expect(chart.getByRole('button', { name: new RegExp(`^Mia ${surname} Center of the tree`) })).toBeVisible()
  await expectAccessible(page)
})

/**
 * The case from issue #84, made up: Anton has a family with Berta (child
 * Carl) and one with no known partner (Dora, Emil); Carl and his partner
 * Frieda have Gustav and Hanna.
 */
async function twoFamilies(page: Page) {
  const surname = unique('Lines', page)
  const api = page.request
  const person = async (givenNames: string, sex: string) =>
    ((await (await api.post('/api/persons', { data: { givenNames, surname, sex } })).json()) as { id: number }).id
  const family = async (partner1Id: number, partner2Id: number | null, children: number[]) => {
    const res = await api.post('/api/families', { data: { partner1Id, partner2Id, unionType: 'married' } })
    expect(res.ok()).toBe(true)
    const { id } = (await res.json()) as { id: number }
    for (const child of children) {
      const put = await api.put(`/api/families/${id}/children/${child}`, {
        data: { relationPartner1: 'birth', relationPartner2: 'birth' },
      })
      expect(put.ok()).toBe(true)
    }
    return id
  }
  const [anton, berta, carl, dora, emil, frieda, gustav, hanna] = await Promise.all(
    [
      ['Anton', 'M'],
      ['Berta', 'F'],
      ['Carl', 'M'],
      ['Dora', 'F'],
      ['Emil', 'M'],
      ['Frieda', 'F'],
      ['Gustav', 'M'],
      ['Hanna', 'F'],
    ].map(([name, sex]) => person(name!, sex!)),
  )
  const couple = await family(anton!, berta!, [carl!])
  const alone = await family(anton!, null, [dora!, emil!])
  await family(carl!, frieda!, [gustav!, hanna!])
  return { surname, anton: anton!, couple, alone }
}

/**
 * Waits until the chart has finished re-framing itself: it animates to fit after every layout
 * change, and a hover during that animation lands on whatever slides under the cursor.
 */
async function chartSettled(page: Page) {
  const viewport = page.locator('.react-flow__viewport')
  await expect(async () => {
    const before = await viewport.getAttribute('style')
    await page.waitForTimeout(300)
    expect(await viewport.getAttribute('style')).toBe(before)
  }).toPass()
}

test('family lines: each family has its own junction and lines', async ({ page }) => {
  await login(page)
  const { surname, anton, couple, alone } = await twoFamilies(page)
  await page.goto(`/tree?root=${anton}&view=hourglass&gen=3`)
  const chart = page.getByRole('group', { name: 'Family tree chart' })
  const card = (name: string) => chart.getByRole('button', { name: new RegExp(`^♂?♀?${name} ${surname}`) })
  for (const name of ['Anton', 'Berta', 'Carl', 'Dora', 'Emil', 'Frieda', 'Gustav', 'Hanna']) {
    await expect(card(name)).toBeVisible()
  }
  await chartSettled(page)

  const box = async (selector: string) => (await page.locator(selector).boundingBox())!
  const [a, b, j1, j2] = await Promise.all([
    card('Anton').boundingBox(),
    card('Berta').boundingBox(),
    box(`.react-flow__node[data-id="f${couple}"] > div:not(.react-flow__handle)`),
    box(`.react-flow__node[data-id="f${alone}"] > div:not(.react-flow__handle)`),
  ])
  const mid = (r: { x: number; width: number }) => r.x + r.width / 2
  // Anton and Berta's junction sits between them, the other family hangs below Anton alone.
  expect(mid(j1)).toBeGreaterThan(a!.x + a!.width)
  expect(mid(j1)).toBeLessThan(b!.x)
  expect(mid(j2)).toBeGreaterThan(a!.x)
  expect(mid(j2)).toBeLessThan(a!.x + a!.width)
  expect(j2.y).toBeGreaterThan(a!.y + a!.height)
  await expect(page.locator(`.react-flow__node[data-id="f${alone}"] > div:not(.react-flow__handle)`)).toHaveAttribute(
    'title',
    `Family of Anton ${surname}, other parent unknown`,
  )

  // Hovering or focusing a person highlights their lines only.
  const hot = page.locator('.react-flow__edges [data-hot]')
  await expect(hot).toHaveCount(0)
  await card('Frieda').hover()
  await expect(hot).toHaveCount(4)
  await page.mouse.move(0, 0)
  await expect(hot).toHaveCount(0)
  const junction = (id: number) => page.locator(`.react-flow__node[data-id="f${id}"] [data-tree-junction]`)
  await junction(alone).hover()
  await expect(hot).not.toHaveCount(0)
  const hoverCount = await hot.count()
  await page.mouse.move(0, 0)
  await expect(hot).toHaveCount(0)
  await card('Anton').focus()
  await expect(hot).toHaveCount(6)

  // Tab goes on from Anton to his families, which light up like on hover.
  const families = [
    { id: couple, name: `Family of Anton ${surname} and Berta ${surname}` },
    { id: alone, name: `Family of Anton ${surname}, other parent unknown` },
  ]
  const reached: string[] = []
  for (let i = 0; i < families.length; i++) {
    await page.keyboard.press('Tab')
    const focused = page.locator(':focus')
    await expect(focused).toHaveAttribute('role', 'img')
    reached.push((await focused.getAttribute('aria-label'))!)
  }
  expect(reached.sort()).toEqual(families.map((f) => f.name).sort())
  await junction(alone).focus()
  await expect(page.getByRole('img', { name: families[1]!.name })).toBeFocused()
  await expect(hot).toHaveCount(hoverCount)
  // The arrow keys lead from a family back to its people.
  await page.keyboard.press('ArrowDown')
  await expect(page.locator(':focus')).toHaveAttribute('data-tree-person')
  await card('Anton').focus()
  await expectAccessible(page)

  await chooseTheme(page, 'Dark')
  await expect(page.locator('html')).toHaveClass(/dark/)
  await expect(card('Hanna')).toBeVisible()
  await expectAccessible(page)
  await chooseTheme(page, 'Light')
})
