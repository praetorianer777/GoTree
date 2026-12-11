import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import type { PersonRef, Story } from '../api/types'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'
import { Markdown } from './Markdown'

const anna: PersonRef = {
  id: 2,
  givenNames: 'Anna',
  surname: 'Weber',
  sex: 'F',
  birthDate: '1925',
  deathDate: '2001',
  living: false,
  portrait: null,
}
const paul: PersonRef = {
  id: 3,
  givenNames: 'Paul',
  surname: 'Weber',
  sex: 'M',
  birthDate: '1922',
  deathDate: '1990',
  living: false,
  portrait: null,
}

const wedding: Story = {
  id: 7,
  title: 'The wedding',
  text: '# Rain\n\nIt **rained** all day.\nWe danced *anyway*.',
  date: '12 JUN 1950',
  place: { id: 1, fullName: 'Leipzig, Sachsen' },
  kind: 'diary',
  mood: 'positive',
  author: anna,
  privacy: 'family',
  links: [
    { entityType: 'event', entityId: 11, persons: [paul, anna], eventType: 'MARR', eventDate: '12 JUN 1950' },
    { entityType: 'person', entityId: 3, persons: [paul] },
  ],
  citations: [],
  createdAt: '',
  updatedAt: '',
}

describe('story page', () => {
  it('shows the text, the recording with its transcript and whom it is about, and saves edits', async () => {
    let sent: unknown
    mockApi({
      'GET /api/stories/7': [200, wedding],
      'GET /api/media': [
        200,
        [{ id: 9, kind: 'audio', mime: 'audio/mpeg', title: 'Anna remembers', width: null, height: null }],
      ],
      'GET /api/media/9': [
        200,
        {
          id: 9,
          kind: 'audio',
          title: 'Anna remembers',
          transcript: 'We had cake in the rain.',
          links: [],
          regions: [],
        },
      ],
      'PUT /api/stories/7': (body) => {
        sent = body
        return [200, wedding]
      },
    })
    const { container } = renderApp('/stories/7')

    expect(await screen.findByRole('heading', { level: 1, name: 'The wedding' })).toBeInTheDocument()
    expect(screen.getByText('Diary entry · 12 JUN 1950 · Happy · Leipzig, Sachsen')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Anna Weber' })).toHaveAttribute('href', '/people/2')
    expect(screen.getByRole('heading', { level: 2, name: 'Rain' })).toBeInTheDocument()
    expect(screen.getByText('rained').tagName).toBe('STRONG')
    expect(await screen.findByText('We had cake in the rain.')).toBeInTheDocument()
    const about = screen.getByRole('region', { name: 'Who it is about' })
    expect(
      within(about).getByRole('link', { name: 'Marriage of Paul Weber and Anna Weber, 12 JUN 1950' }),
    ).toHaveAttribute('href', '/people/3')
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    const dialog = screen.getByRole('dialog', { name: 'Edit story' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove Paul Weber' }))
    fireEvent.click(within(dialog).getByRole('radio', { name: /Private/ }))
    fireEvent.click(within(dialog).getByRole('button', { name: /^Save/ }))
    await waitFor(() =>
      expect(sent).toMatchObject({
        title: 'The wedding',
        kind: 'diary',
        mood: 'positive',
        authorId: 2,
        privacy: 'private',
        links: [{ entityType: 'event', entityId: 11 }],
      }),
    )
  })
})

describe('stories list', () => {
  it('filters by kind', async () => {
    const fetchMock = mockApi({
      'GET /api/stories': [200, [{ ...wedding, excerpt: 'Rain It rained all day.', hasRecording: true }]],
    })
    renderApp('/stories')
    expect(await screen.findByRole('link', { name: /The wedding/ })).toHaveTextContent('with recording')
    fireEvent.change(screen.getByRole('combobox', { name: 'Kind' }), { target: { value: 'diary' } })
    await waitFor(() => expect(fetchMock.mock.calls.some(([url]) => String(url).includes('kind=diary'))).toBe(true))
  })
})

describe('markdown', () => {
  it('renders text as text and keeps only safe links', () => {
    render(
      <MemoryRouter>
        <Markdown
          text={'<b>not bold</b> [bad](javascript:alert(1)) [good](https://example.org)\n\n- one\n- two\n\n> quoted'}
        />
      </MemoryRouter>,
    )
    expect(screen.getByText(/<b>not bold<\/b>/)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'bad' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'good' })).toHaveAttribute('href', 'https://example.org')
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.getByText('quoted').closest('blockquote')).not.toBeNull()
  })
})
