import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { PersonRef, RecordTemplate, Transcription } from '../api/types'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'

const census: RecordTemplate = {
  key: 'census',
  name: 'census',
  builtin: true,
  eventType: 'CENS',
  roles: [
    { key: 'head', label: '', kind: 'principal', participant: '' },
    { key: 'spouse', label: '', kind: 'participant', participant: 'spouse' },
  ],
  columns: ['given', 'surname', 'age'],
}

const johann: PersonRef = {
  id: 5,
  givenNames: 'Johann',
  surname: 'Maier',
  sex: 'M',
  birthDate: '1861',
  deathDate: '',
  living: false,
  portrait: null,
}

const draft = (rows: Transcription['rows']): Transcription => ({
  id: 9,
  templateKey: 'census',
  title: '',
  source: null,
  page: '',
  date: '1900',
  place: null,
  notes: '',
  rows,
  status: 'draft',
  eventId: null,
  appliedAt: null,
  persons: {},
  createdAt: '',
  updatedAt: '1',
})

describe('transcription', () => {
  it('matches a row to an existing person and adds the record', async () => {
    const sent: { match?: unknown; create?: unknown } = {}
    mockApi({
      'GET /api/templates': [200, [census]],
      'POST /api/transcriptions/match': (body) => {
        sent.match = body
        return [200, [[{ person: johann, score: 0.92 }]]]
      },
      'POST /api/transcriptions': (body) => {
        sent.create = body
        return [201, draft((body as Transcription).rows)]
      },
      'POST /api/transcriptions/9/apply': [
        200,
        {
          ...draft([]),
          status: 'applied',
          eventId: 3,
          created: [],
          facts: 1,
          rows: [{ line: '12', role: 'head', values: {}, action: 'person', personId: 5 }],
          persons: { 5: johann },
        },
      ],
    })
    const { container } = renderApp('/transcribe/new?template=census')

    const card = await screen.findByRole('group', { name: 'Person 1' })
    fireEvent.change(within(card).getByLabelText('Line'), { target: { value: '12' } })
    fireEvent.change(within(card).getByLabelText('Role'), { target: { value: 'head' } })
    fireEvent.change(within(card).getByLabelText('Given names'), { target: { value: 'Johann' } })
    fireEvent.change(within(card).getByLabelText('Surname'), { target: { value: 'Meyer' } })
    fireEvent.change(within(card).getByLabelText('Age'), { target: { value: '39' } })
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: 'Find matches in the tree' }))
    const match = await within(card).findByRole('radio', { name: /Johann Maier.*92 % match/ })
    expect(match).toBeChecked()
    expect(within(card).getByRole('radio', { name: 'A new person' })).not.toBeChecked()
    expect(sent.match).toMatchObject({
      rows: [{ line: '12', role: 'head', values: { given: 'Johann', surname: 'Meyer', age: '39' } }],
    })
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: 'Add to the tree' }))
    expect(
      await screen.findByText('Added to the tree: the event, 1 further fact and 0 new people.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open Johann Maier' })).toHaveAttribute('href', '/people/5')
    await waitFor(() =>
      expect(sent.create).toMatchObject({ templateKey: 'census', rows: [{ action: 'person', personId: 5 }] }),
    )
  })

  it('keeps the editor and its status when a save refreshes the draft (#157)', async () => {
    let version = 1
    const sent: unknown[] = []
    const fetchMock = mockApi({
      'GET /api/templates': [200, [census]],
      'GET /api/transcriptions/9': () => [200, { ...draft([]), updatedAt: String(version) }],
      'PUT /api/transcriptions/9': (body) => {
        sent.push(body)
        version++
        return [200, { ...draft([]), updatedAt: String(version) }]
      },
    })
    renderApp('/transcribe/9')
    const title = await screen.findByLabelText('Title')
    fireEvent.change(title, { target: { value: 'Census 1900, Halle' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }))
    expect(await screen.findByText('Draft saved.')).toBeInTheDocument()
    await waitFor(() =>
      expect(fetchMock.mock.calls.filter(([url]) => String(url).endsWith('/api/transcriptions/9')).length).toBeGreaterThan(2),
    )
    expect(screen.getByText('Draft saved.')).toBeInTheDocument()
    expect(screen.getByLabelText('Title')).toBe(title)
    expect(sent).toEqual([expect.objectContaining({ title: 'Census 1900, Halle' })])
  })

  it('keeps the editor when a new draft is saved for the first time (#157)', async () => {
    let posts = 0
    mockApi({
      'GET /api/templates': [200, [census]],
      'GET /api/transcriptions/9': [200, draft([])],
      'POST /api/transcriptions': () => {
        posts++
        return [201, draft([])]
      },
      'PUT /api/transcriptions/9': [200, draft([])],
    })
    renderApp('/transcribe/new?template=census')
    const title = await screen.findByLabelText('Title')
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }))
    expect(await screen.findByText('Draft saved.')).toBeInTheDocument()
    expect(screen.getByLabelText('Title')).toBe(title)
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }))
    await waitFor(() => expect(screen.getByText('Draft saved.')).toBeInTheDocument())
    expect(posts).toBe(1)
  })

  it('keeps matches with their rows when a row is removed while matching (#157)', async () => {
    mockApi({
      'GET /api/templates': [200, [census]],
      'POST /api/transcriptions/match': [200, [[{ person: johann, score: 0.92 }], []]],
    })
    renderApp('/transcribe/new?template=census')
    fireEvent.click(await screen.findByRole('button', { name: '+ Add a person' }))
    const second = screen.getByRole('group', { name: 'Person 2' })
    fireEvent.change(within(second).getByLabelText('Given names'), { target: { value: 'Maria' } })
    fireEvent.click(screen.getByRole('button', { name: 'Find matches in the tree' }))
    fireEvent.click(screen.getByRole('button', { name: 'Remove person 1' }))
    expect(await screen.findByText('No similar person in the tree.')).toBeInTheDocument()
    const left = screen.getByRole('group', { name: 'Person 1' })
    expect(within(left).getByLabelText('Given names')).toHaveValue('Maria')
    expect(within(left).getByRole('radio', { name: 'A new person' })).toBeChecked()
    expect(within(left).queryByRole('radio', { name: /Johann/ })).not.toBeInTheDocument()
  })
})
