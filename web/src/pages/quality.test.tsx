import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { CheckReport, DateProposals, MissingReport, PersonRef, RelationshipReport } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const person = (id: number, givenNames: string, sex: PersonRef['sex'] = 'U'): PersonRef => ({
  id,
  givenNames,
  surname: 'Weber',
  sex,
  birthDate: '',
  deathDate: '',
  living: false,
  portrait: null,
})

const checks: CheckReport = {
  findings: [
    { origin: 'check:birth_after_death:1:0:0', rule: 'birth_after_death', severity: 'error', personId: 1 },
    { origin: 'check:parent_too_young:2:0:1', rule: 'parent_too_young', severity: 'warning', personId: 2, otherPersonId: 1, familyId: 5, years: 9 },
  ],
  persons: { 1: person(1, 'Anna', 'F'), 2: person(2, 'Paul', 'M') },
  taskIds: {},
}

const proposals: DateProposals = {
  items: [
    { eventId: 10, type: 'BIRT', customLabel: '', personId: 1, familyId: null, personIds: [1], raw: '12.3.1850', proposed: '12 MAR 1850', wasValid: true },
    { eventId: 11, type: 'MARR', customLabel: '', personId: null, familyId: 5, personIds: [1, 2], raw: 'ca. 1870', proposed: 'ABT 1870', wasValid: false },
  ],
  unreadable: 1,
  persons: { 1: person(1, 'Anna'), 2: person(2, 'Paul') },
}

describe('data quality page', () => {
  it('lists findings and rewrites the dates left selected', async () => {
    let sent: unknown
    mockApi({
      'GET /api/checks': [200, checks],
      'GET /api/dates/proposals': [200, proposals],
      'POST /api/dates/normalize': (body) => {
        sent = body
        return [200, { updated: 1, skipped: 0 }]
      },
    })
    const { container } = renderApp('/quality')

    expect(await screen.findByText('Anna Weber was born after they died.')).toBeInTheDocument()
    expect(screen.getByText('Paul Weber was born when Anna Weber was at most 9.')).toBeInTheDocument()
    expect(screen.getByText('2 possible problems')).toHaveAttribute('role', 'status')

    fireEvent.change(screen.getByLabelText('Show'), { target: { value: 'parent_too_young' } })
    expect(screen.queryByText('Anna Weber was born after they died.')).not.toBeInTheDocument()

    const marriage = await screen.findByRole('checkbox', { name: /ca\. 1870 becomes ABT 1870/ })
    expect(screen.getByRole('checkbox', { name: /12\.3\.1850 becomes 12 MAR 1850/ })).toBeChecked()
    expect(screen.getByText(/family of Anna Weber & Paul Weber/)).toBeInTheDocument()
    expect(screen.getByText(/1 date cannot be read at all/)).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(marriage)
    fireEvent.click(screen.getByRole('button', { name: 'Rewrite 1 date' }))
    expect(await screen.findByText('1 date rewritten.')).toBeInTheDocument()
    expect(sent).toEqual({ changes: [{ eventId: 10, raw: '12.3.1850', date: '12 MAR 1850' }] })
  })
})

const missing: MissingReport = {
  items: [
    { personId: 2, gaps: [{ kind: 'sex' }, { kind: 'parents', origin: 'missing:missing_parents:2' }, { kind: 'photo' }] },
    {
      personId: 1,
      gaps: [
        { kind: 'death', origin: 'missing:missing_death:1' },
        { kind: 'parents', origin: 'missing:missing_parents:1' },
      ],
    },
  ],
  counts: { sex: 1, birth_date: 0, birthplace: 0, parents: 2, death: 1, birth_source: 0, photo: 1 },
  persons: { 1: { ...person(1, 'Anna', 'F'), birthDate: '1850' }, 2: person(2, 'Paul') },
  taskIds: { 'missing:missing_parents:1': 7 },
}

describe('findings', () => {
  it('says when a task cannot be made (#157)', async () => {
    mockApi({
      'GET /api/checks': [200, checks],
      'GET /api/dates/proposals': [200, { items: [], unreadable: 0, persons: {} }],
      'POST /api/research/tasks': [500, { error: 'database is locked' }],
    })
    renderApp('/quality')
    fireEvent.click(await screen.findByRole('button', { name: 'Make a task: Anna Weber was born after they died.' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not do that: database is locked')
  })
})

describe('missing information tab', () => {
  it('filters people by what is missing and makes a research task', async () => {
    let sent: unknown
    mockApi({
      'GET /api/missing': [200, missing],
      'POST /api/research/tasks': (body) => {
        sent = body
        return [201, { id: 8 }]
      },
    })
    const { container } = renderApp('/quality/missing')

    expect(await screen.findByRole('link', { name: 'Missing information' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: 'Problems and dates' })).not.toHaveAttribute('aria-current')
    expect(await screen.findByText('2 people')).toHaveAttribute('role', 'status')
    const list = screen.getByRole('list', { name: 'Everything' })
    expect(within(list).getByRole('link', { name: 'Anna Weber' })).toHaveAttribute('href', '/people/1')
    expect(within(list).getByText('Sex unknown · No parents · No photo')).toBeInTheDocument()
    expect(within(list).queryByRole('button')).not.toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'No parents 2' })).not.toBeChecked()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('radio', { name: 'No parents 2' }))
    const parents = screen.getByRole('list', { name: 'No parents' })
    expect(within(parents).getByRole('link', { name: /Task created/ })).toHaveAttribute('href', '/research')
    fireEvent.click(within(parents).getByRole('button', { name: 'Make a task: Find the parents of Paul Weber' }))
    await waitFor(() =>
      expect(sent).toEqual({
        title: 'Find the parents of Paul Weber',
        status: 'open',
        priority: 'normal',
        dueOn: '',
        notes: '',
        origin: 'missing:missing_parents:2',
        links: [{ entityType: 'person', entityId: 2 }],
      }),
    )

    fireEvent.click(screen.getByRole('radio', { name: 'No death or burial 1' }))
    expect(screen.getByText('1 person')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Paul Weber' })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('radio', { name: 'Sex unknown 1' }))
    expect(screen.queryByRole('button', { name: /Make a task/ })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('radio', { name: 'No birth date 0' }))
    expect(screen.getByText('Nobody is missing this.')).toBeInTheDocument()
  })

  it('pages long lists and offers no tasks to viewers', async () => {
    const many: MissingReport = {
      items: Array.from({ length: 150 }, (_, i) => ({ personId: i + 1, gaps: [{ kind: 'death', origin: `missing:missing_death:${i + 1}` }] })),
      counts: { sex: 0, birth_date: 0, birthplace: 0, parents: 0, death: 150, birth_source: 0, photo: 0 },
      persons: Object.fromEntries(Array.from({ length: 150 }, (_, i) => [i + 1, person(i + 1, `P${i + 1}`)])),
      taskIds: {},
    }
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree, role: 'viewer' } }],
      'GET /api/missing': [200, many],
    })
    renderApp('/quality/missing?kind=death')

    expect(await screen.findByText('150 people')).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'No death or burial 150' })).toBeChecked()
    expect(screen.getAllByRole('link', { name: /^P\d+ Weber$/ })).toHaveLength(100)
    expect(screen.queryByRole('button', { name: /Make a task/ })).not.toBeInTheDocument()
    expect(screen.getByText('100 of 150 shown')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Show 50 more' }))
    expect(screen.getAllByRole('link', { name: /^P\d+ Weber$/ })).toHaveLength(150)
    expect(screen.queryByRole('button', { name: /Show/ })).not.toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('link', { name: 'P101 Weber' })).toHaveFocus())
  })

  it('sends unknown tabs back to the first one', async () => {
    mockApi({ 'GET /api/checks': [200, { ...checks, findings: [] }], 'GET /api/dates/proposals': [200, { ...proposals, items: [] }] })
    renderApp('/quality/nope')
    expect(await screen.findByRole('link', { name: 'Problems and dates' })).toHaveAttribute('aria-current', 'page')
  })
})

describe('relationship page', () => {
  it('names the relationship and shows the path', async () => {
    const rep: RelationshipReport = {
      a: 1,
      b: 4,
      kind: 'blood',
      kinship: { up: 1, down: 2, half: false, adoptive: false, ancestors: [-7], path: [1, -7, 3, 4] },
      others: [],
      persons: { 1: person(1, 'Anna', 'F'), 3: person(3, 'Berta', 'F'), 4: person(4, 'Clara', 'F') },
    }
    mockApi({
      'GET /api/persons/1': [200, { ...person(1, 'Anna', 'F'), events: [] }],
      'GET /api/persons/4': [200, { ...person(4, 'Clara', 'F'), events: [] }],
      'GET /api/relationship': [200, rep],
    })
    const { container } = renderApp('/relationship?a=1&b=4')

    expect(await screen.findByText('Clara Weber is Anna Weber’s niece.')).toBeInTheDocument()
    const steps = within(screen.getByRole('region', { name: 'How they are connected' })).getAllByRole('listitem')
    expect(steps.map((s) => s.textContent)).toEqual([
      'Anna Weber',
      'parent of the previousunknown parents',
      'child of the previousBerta Weber',
      'child of the previousClara Weber',
    ])
    await waitFor(async () => expect(await axeViolations(container)).toEqual([]))
  })
})
