import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { PersonRef, TreeGraph } from '../api/types'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'

const person = (id: number, givenNames: string, extra: Partial<PersonRef> = {}): PersonRef => ({
  id,
  givenNames,
  surname: 'Weber',
  sex: 'U',
  birthDate: '',
  deathDate: '',
  living: false,
  portrait: null,
  ...extra,
})

const graph: TreeGraph = {
  rootId: 1,
  persons: {
    '1': person(1, 'Paul', { sex: 'M', birthDate: '1890' }),
    '2': person(2, 'Hans', { sex: 'M' }),
    '3': person(3, 'Maria', { sex: 'F' }),
    '4': person(4, 'Eva', { sex: 'F' }),
    '5': person(5, 'Mia'),
  },
  families: [
    {
      id: 10,
      partner1Id: 2,
      partner2Id: 3,
      unionType: 'married',
      children: [{ personId: 1, relationPartner1: 'birth', relationPartner2: 'birth' }],
    },
    {
      id: 11,
      partner1Id: 1,
      partner2Id: 4,
      unionType: 'married',
      children: [{ personId: 5, relationPartner1: 'birth', relationPartner2: 'birth' }],
    },
  ],
  truncated: false,
}

describe('tree page', () => {
  it('draws the chart with one tab stop and selects a person', async () => {
    const fetchMock = mockApi({ 'GET /api/tree/1': [200, graph] })
    renderApp('/tree?root=1&view=hourglass&gen=2')

    expect(await screen.findByRole('heading', { level: 1, name: 'Tree of Paul Weber' })).toBeInTheDocument()
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    const paul = await within(chart).findByRole('button', { name: /^Paul Weber/ })
    expect(paul).toHaveAttribute('aria-current', 'true')
    expect(paul).toHaveAccessibleName(expect.stringContaining('Male'))
    // Only the root is in the tab order; arrow keys reach the others.
    const tabbable = within(chart)
      .getAllByRole('button')
      .filter((b) => b.getAttribute('tabindex') === '0')
    expect(tabbable.map((b) => b.dataset.treePerson)).toEqual(['1'])

    expect(fetchMock.mock.calls.some(([url]) => String(url).includes('/api/tree/1?up=2&down=2'))).toBe(true)
    expect(screen.getByText('5 people shown.')).toHaveAttribute('role', 'status')

    // fireEvent instead of userEvent: a pointer-down would reach d3-zoom,
    // which needs event.view, and jsdom leaves it null. Real clicks are
    // covered by the Playwright tests.
    fireEvent.click(within(chart).getByRole('button', { name: /^Eva Weber/ }))
    await waitFor(() =>
      expect(within(chart).getByRole('button', { name: /^Eva Weber/ })).toHaveAttribute('aria-pressed', 'true'),
    )
    const panel = await screen.findByRole('region', { name: 'Eva Weber' })
    expect(within(panel).getByRole('button', { name: 'Center tree here' })).toBeInTheDocument()
    expect(within(panel).getByRole('link', { name: 'Open page' })).toHaveAttribute('href', '/people/4')
  })

  it('puts the families of the person in focus in the tab order, named and highlighted', async () => {
    mockApi({ 'GET /api/tree/1': [200, graph] })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    const paul = await within(chart).findByRole('button', { name: /^Paul Weber/ })
    const parents = within(chart).getByRole('img', { name: 'Family of Hans Weber and Maria Weber' })
    const own = within(chart).getByRole('img', { name: 'Family of Paul Weber and Eva Weber' })
    expect(parents).toHaveAttribute('tabindex', '0')
    expect(own).toHaveAttribute('tabindex', '0')
    // After the card in the page, so Tab goes from Paul on to his families.
    for (const j of [parents, own]) {
      expect(paul.compareDocumentPosition(j) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    }

    fireEvent.focus(own)
    await waitFor(() => expect(own).toHaveClass('border-brand-600'))
    fireEvent.blur(own)
    await waitFor(() => expect(own).not.toHaveClass('border-brand-600'))

    fireEvent.keyDown(own, { key: 'ArrowDown' })
    const mia = within(chart).getByRole('button', { name: /^Mia Weber/ })
    await waitFor(() => expect(mia).toHaveAttribute('tabindex', '0'))
    // Mia's only family in view is her parents'; the grandparents' leaves the tab order.
    await waitFor(() => expect(parents).toHaveAttribute('tabindex', '-1'))
    expect(own).toHaveAttribute('tabindex', '0')
  })

  it('leaves the focus in the search box when a card was about to take it', async () => {
    mockApi({ 'GET /api/tree/1': [200, graph] })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    await within(chart).findByRole('button', { name: /^Paul Weber/ })
    const own = within(chart).getByRole('img', { name: 'Family of Paul Weber and Eva Weber' })
    own.focus()

    // The arrow key moves the focus to Mia a frame later; "/" comes first.
    fireEvent.keyDown(own, { key: 'ArrowDown' })
    fireEvent.keyDown(document.body, { key: '/' })
    const box = within(chart).getByRole('combobox', { name: 'Find a person in the chart' })
    expect(box).toHaveFocus()
    await new Promise((r) => setTimeout(r, 400))
    expect(box).toHaveFocus()
  })

  it('finds a person in the chart and selects them', async () => {
    mockApi({
      'GET /api/tree/1': [200, graph],
      'GET /api/persons': [200, { items: [graph.persons['4'], person(9, 'Eva', { surname: 'Otto' })], total: 2 }],
    })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    await within(chart).findByRole('button', { name: /^Paul Weber/ })

    fireEvent.keyDown(document.body, { key: '/' })
    const box = within(chart).getByRole('combobox', { name: 'Find a person in the chart' })
    expect(box).toHaveFocus()
    fireEvent.change(box, { target: { value: 'eva' } })

    const list = await within(chart).findByRole('listbox', { name: 'People found' })
    const inChart = within(list).getByRole('group', { name: 'In the chart' })
    expect(
      within(inChart)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Eva Weber'])
    // Eva Weber comes back from the server too, but is listed once.
    const others = await within(list).findByRole('group', { name: 'Elsewhere in the tree' })
    expect(
      within(others)
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Eva Otto'])
    expect(await screen.findByText('1 in the chart, 1 elsewhere in the tree.')).toHaveAttribute('role', 'status')

    fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(box).toHaveAttribute('aria-activedescendant', within(inChart).getByRole('option').id)
    fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() =>
      expect(within(chart).getByRole('button', { name: /^Eva Weber/ })).toHaveAttribute('aria-pressed', 'true'),
    )
    expect(await screen.findByRole('region', { name: 'Eva Weber' })).toBeInTheDocument()
    expect(box).toHaveValue('')
    expect(box).toHaveAttribute('aria-expanded', 'false')
  })

  it('centers the tree on someone found outside the chart', async () => {
    const otto = person(9, 'Otto')
    mockApi({
      'GET /api/tree/1': [200, graph],
      'GET /api/tree/9': [200, { rootId: 9, persons: { '9': otto }, families: [], truncated: false }],
      'GET /api/persons': [200, { items: [graph.persons['1'], otto], total: 2 }],
    })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    await within(chart).findByRole('button', { name: /^Paul Weber/ })

    const box = within(chart).getByRole('combobox', { name: 'Find a person in the chart' })
    fireEvent.focus(box)
    fireEvent.change(box, { target: { value: 'otto' } })
    const others = await within(chart).findByRole('group', { name: 'Elsewhere in the tree' })
    fireEvent.click(within(others).getByRole('option', { name: 'Otto Weber' }))

    expect(await screen.findByRole('heading', { level: 1, name: 'Tree of Otto Weber' })).toBeInTheDocument()
  })

  it('clears the search on Escape and returns to the chart', async () => {
    mockApi({ 'GET /api/tree/1': [200, graph], 'GET /api/persons': [200, { items: [], total: 0 }] })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    const paul = await within(chart).findByRole('button', { name: /^Paul Weber/ })

    const box = within(chart).getByRole('combobox', { name: 'Find a person in the chart' })
    box.focus()
    fireEvent.change(box, { target: { value: 'mia' } })
    expect(await within(chart).findByRole('option', { name: 'Mia Weber' })).toBeInTheDocument()
    fireEvent.keyDown(box, { key: 'Escape' })
    expect(box).toHaveValue('')
    expect(paul).toHaveFocus()
  })

  it('switches to the lineage style and remembers it', async () => {
    localStorage.clear()
    mockApi({ 'GET /api/tree/1': [200, graph] })
    const { unmount } = renderApp('/tree?root=1&view=hourglass&gen=2')
    const chart = await screen.findByRole('group', { name: 'Family tree chart' })
    await within(chart).findByRole('button', { name: /^Paul Weber/ })

    fireEvent.click(screen.getByRole('radio', { name: 'Lineage' }))
    expect(await within(chart).findByRole('button', { name: /^Hans Weber Father/ })).toBeInTheDocument()
    expect(within(chart).getByRole('button', { name: /^Mia Weber Child/ })).toBeInTheDocument()
    expect(within(chart).getByRole('button', { name: /^Paul Weber Center of the tree/ })).toHaveAttribute(
      'aria-current',
      'true',
    )
    expect(within(chart).getByText('Weber family')).toBeInTheDocument()
    expect(within(chart).getByText('Est. 1890')).toBeInTheDocument()
    expect(within(chart).getByText('Generation I · Parents')).toBeInTheDocument()
    expect(within(chart).getByText('Generation III · Children')).toBeInTheDocument()
    expect(localStorage.getItem('gotree.treeStyle')).toBe('lineage')

    unmount()
    mockApi({ 'GET /api/tree/1': [200, graph] })
    renderApp('/tree?root=1&view=hourglass&gen=2')
    expect(await screen.findByRole('radio', { name: 'Lineage' })).toBeChecked()
    localStorage.clear()
  })

  it('shows the same tree as nested lists', async () => {
    mockApi({ 'GET /api/tree/1': [200, graph] })
    const { container } = renderApp('/tree?root=1&view=hourglass&gen=2&mode=list')

    const ancestors = await screen.findByRole('region', { name: 'Ancestors' })
    const parents = within(ancestors).getByRole('list', { name: 'Parents of Paul Weber' })
    expect(within(parents).getByRole('link', { name: 'Hans Weber' })).toHaveAttribute('href', '/people/2')
    const descendants = screen.getByRole('region', { name: 'Descendants' })
    expect(within(descendants).getByRole('link', { name: 'Eva Weber' })).toBeInTheDocument()
    const children = within(descendants).getByRole('list', { name: 'Children of Paul Weber' })
    expect(within(children).getByRole('link', { name: 'Mia Weber' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('hides partners with blood relatives only', async () => {
    mockApi({ 'GET /api/tree/1': [200, graph] })
    renderApp('/tree?root=1&view=descendants&mode=list&blood=1')
    const descendants = await screen.findByRole('region', { name: 'Descendants' })
    expect(within(descendants).queryByRole('link', { name: 'Eva Weber' })).toBeNull()
    expect(within(descendants).getByRole('link', { name: 'Mia Weber' })).toBeInTheDocument()
  })

  it('starts from the first person when there is no root', async () => {
    localStorage.clear()
    mockApi({
      'GET /api/persons': [200, { items: [graph.persons['1']], total: 1 }],
      'GET /api/tree/1': [200, graph],
    })
    renderApp('/tree')
    expect(await screen.findByRole('heading', { level: 1, name: 'Tree of Paul Weber' })).toBeInTheDocument()
  })

  it('starts from the first person when the last root is gone (#157)', async () => {
    localStorage.setItem('gotree.treeRoot', '77')
    mockApi({
      'GET /api/persons': [200, { items: [graph.persons['1']], total: 1 }],
      'GET /api/tree/1': [200, graph],
    })
    renderApp('/tree')
    expect(await screen.findByRole('heading', { level: 1, name: 'Tree of Paul Weber' })).toBeInTheDocument()
    expect(localStorage.getItem('gotree.treeRoot')).toBe('1')
  })
})
