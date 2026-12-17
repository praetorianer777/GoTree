import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { ImportReport } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const report: ImportReport = {
  format: 'gramps',
  version: '6.0.8',
  encoding: 'UTF-8',
  source: 'Gramps',
  counts: { persons: 4, families: 1, media: 1, heirlooms: 2 },
  tags: [{ path: 'person.tagref', count: 1, outcome: 'dropped', reason: 'GoTree has no tags' }],
  warnings: [],
  invalidDates: 0,
  invalidDateExamples: [],
  brokenReferences: [],
  missingMedia: ['O0002: gone.jpg (Lost photo)'],
  durationMs: 120,
}

describe('Gramps import', () => {
  it('sends the Gramps file with its media and shows what is missing', async () => {
    const fetchMock = mockApi({
      'GET /api/persons': [200, { items: [], total: 0 }],
      'POST /api/import/gramps': [200, report],
    })
    const { container } = renderApp('/import-export')
    const user = userEvent.setup()
    await user.upload(await screen.findByLabelText('File to import'), new File(['<database/>'], 'family.gramps'))
    await user.upload(screen.getByLabelText('Media files (optional)'), new File(['zip'], 'media.zip'))
    await user.click(screen.getByRole('button', { name: 'Import' }))

    const result = await screen.findByRole('region', { name: 'Import finished' })
    expect(result).toHaveTextContent('From Gramps 6.0.8, in 0.1 s.')
    expect(within(result).getByText('Media', { exact: true }).nextSibling).toHaveTextContent('1')
    expect(within(result).getByText('Heirlooms', { exact: true }).nextSibling).toHaveTextContent('2')
    expect(within(result).queryByText('Stories', { exact: true })).not.toBeInTheDocument()
    expect(result).toHaveTextContent('1 media file is missing')
    expect(result).toHaveTextContent('O0002: gone.jpg (Lost photo)')
    expect(result).toHaveTextContent('What happened to every part of the Gramps file (0 kept, 1 dropped)')

    const call = fetchMock.mock.calls.find(([url]) => String(url).startsWith('/api/import/gramps'))
    expect(String(call?.[0])).toBe('/api/import/gramps?mode=empty')
    const body = call?.[1]?.body as FormData
    expect((body.get('file') as File).name).toBe('family.gramps')
    expect((body.get('media') as File).name).toBe('media.zip')
    expect(await axeViolations(container)).toEqual([])
  })

  it('asks for no media file with a Gramps package or a GEDCOM file', async () => {
    mockApi({ 'GET /api/persons': [200, { items: [], total: 0 }] })
    renderApp('/import-export')
    const user = userEvent.setup()
    const input = await screen.findByLabelText('File to import')
    await user.upload(input, new File(['x'], 'family.gpkg'))
    expect(screen.queryByLabelText('Media files (optional)')).not.toBeInTheDocument()
    await user.upload(input, new File(['0 HEAD'], 'tree.ged'))
    expect(screen.queryByLabelText('Media files (optional)')).not.toBeInTheDocument()
  })
})

describe('Export check', () => {
  it('is offered to those who may edit the tree only', async () => {
    mockApi({ 'GET /api/persons': [200, { items: [], total: 0 }] })
    const { unmount } = renderApp('/import-export')
    expect(await screen.findByRole('button', { name: 'Check the export' })).toBeInTheDocument()
    unmount()

    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'viewer' } }],
      'GET /api/persons': [200, { items: [], total: 0 }],
    })
    renderApp('/import-export')
    expect(await screen.findByRole('link', { name: 'Download' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Check the export' })).not.toBeInTheDocument()
  })
})
