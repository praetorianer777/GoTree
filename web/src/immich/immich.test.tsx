import { fireEvent, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { ImmichCandidate, ImmichPhoto, ImmichSettings, PersonDetail } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const settings: ImmichSettings = {
  configured: true,
  canManage: true,
  url: 'http://immich:2283',
  keyHint: 'a1b2',
  updatedAt: '2026-12-13T10:00:00Z',
  permissions: ['person.read', 'asset.read', 'face.read', 'asset.view', 'asset.download'],
  optionalPermission: 'server.about',
}

const anna: PersonDetail = {
  id: 7,
  givenNames: 'Anna',
  surname: 'Müller',
  namePrefix: '',
  nameSuffix: '',
  nickname: '',
  sex: 'F',
  isLiving: null,
  living: false,
  notes: '',
  alternateNames: [],
  citations: [],
  portrait: null,
  createdAt: '',
  updatedAt: '',
  events: [],
  parentFamilies: [],
  partnerFamilies: [],
}

const candidate = (id: string, name: string, score: number, extra: Partial<ImmichCandidate> = {}): ImmichCandidate => ({
  id,
  name,
  birthDate: '',
  score,
  linkedTo: null,
  ...extra,
})

const photo = (id: string, extra: Partial<ImmichPhoto> = {}): ImmichPhoto => ({
  id,
  fileName: `${id}.jpg`,
  takenAt: '2001-07-14T12:00:00.000Z',
  width: 400,
  height: 300,
  mediaId: null,
  ...extra,
})

const link = { personId: 7, immichPersonId: 'imm-anna', immichName: 'Anna Müller', createdAt: '' }

describe('Immich settings', () => {
  it('saves the address and a key, which is never shown', async () => {
    let sent: unknown
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': () => [200, sent ? settings : { ...settings, configured: false, url: undefined, keyHint: undefined }],
      'PUT /api/immich/settings': (body) => {
        sent = body
        return [200, settings]
      },
    })
    const { container } = renderApp('/settings')
    const url = await screen.findByLabelText(/^Immich address/)
    expect(screen.getByText('Not set up yet.')).toBeInTheDocument()
    expect(screen.getByText('face.read')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.change(url, { target: { value: 'http://immich:2283' } })
    const key = screen.getByLabelText(/^API key/)
    expect(key).toHaveAttribute('type', 'password')
    fireEvent.change(key, { target: { value: 'secret-a1b2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByText(/API key ending in …a1b2 is stored/)).toBeInTheDocument()
    expect(sent).toEqual({ url: 'http://immich:2283', apiKey: 'secret-a1b2' })
    expect(screen.getByLabelText(/^API key/)).toHaveValue('')
    expect(container.innerHTML).not.toContain('secret-a1b2')
  })

  it('shows field errors and the missing permissions of a test', async () => {
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [200, settings],
      'PUT /api/immich/settings': [
        422,
        { error: 'invalid input', fields: { url: 'enter an http:// or https:// address' } },
      ],
      'POST /api/immich/test': [200, { ok: false, version: 'v2.5.0', missing: ['face.read', 'asset.download'] }],
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'Save' }))
    expect(await screen.findByText('enter an http:// or https:// address')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText('Connected, but the key lacks 2 permissions:')).toBeInTheDocument()
    expect(screen.getAllByText('asset.download')).toHaveLength(2)
    expect(screen.getByText('Immich v2.5.0.')).toBeInTheDocument()
  })

  it('names a rejected key in plain words', async () => {
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [200, settings],
      'POST /api/immich/test': [502, { error: 'Immich rejected the API key', code: 'immich_unauthorized' }],
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText('Immich rejected the API key. Enter a valid key in Settings.')).toBeInTheDocument()
  })

  it('shows only the state to those who may not change it', async () => {
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'editor' } }],
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [200, { ...settings, canManage: false, url: undefined, keyHint: undefined }],
    })
    renderApp('/settings')
    expect(await screen.findByText(/Immich is set up for this tree/)).toBeInTheDocument()
    expect(screen.queryByLabelText(/^Immich address/)).not.toBeInTheDocument()
  })
})

describe('Immich on the person page', () => {
  it('stays away until Immich is set up', async () => {
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': [200, { configured: false, link: null }],
    })
    renderApp('/people/7')
    expect(await screen.findByRole('heading', { name: 'Anna Müller' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Photos in Immich' })).not.toBeInTheDocument()
  })

  it('links a person with the picker, likely matches first', async () => {
    let linked: unknown
    let state = { configured: true, link: null as typeof link | null }
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': () => [200, state],
      'GET /api/persons/7/immich/candidates': [
        200,
        {
          total: 3,
          candidates: [
            candidate('imm-anna', 'Anna Müller', 0.95, { birthDate: '1950-03-12' }),
            candidate('imm-karl', 'Karl Müller', 0.4, {
              linkedTo: {
                id: 8,
                givenNames: 'Karl',
                surname: 'Müller',
                sex: 'M',
                birthDate: '',
                deathDate: '',
                living: false,
                portrait: null,
              },
            }),
            candidate('imm-x', '', 0),
          ],
        },
      ],
      'PUT /api/persons/7/immich': (body) => {
        linked = body
        state = { configured: true, link }
        return [200, link]
      },
      'GET /api/persons/7/immich/assets': [200, { photos: [], page: 1, hasNext: false, total: 0 }],
    })
    renderApp('/people/7')
    expect(await screen.findByText('Not linked to a person in Immich yet.')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Link to Immich' }))

    const dialog = screen.getByRole('dialog', { name: 'Who is Anna Müller in Immich?' })
    expect(await within(dialog).findByText('3 people in Immich')).toBeInTheDocument()
    const likely = within(dialog).getByRole('heading', { name: 'Likely matches' }).parentElement!
    expect(within(likely).getByRole('button', { name: /Anna Müller born/ })).toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: /Karl Müller linked to Karl Müller/ })).toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: 'Unnamed' })).toBeInTheDocument()
    expect(await axeViolations(dialog)).toEqual([])

    fireEvent.click(within(likely).getByRole('button', { name: /Anna Müller/ }))
    expect(await screen.findByText('Linked to “Anna Müller” in Immich.')).toBeInTheDocument()
    expect(linked).toEqual({ immichPersonId: 'imm-anna' })
    expect(await screen.findByText('Immich has no photos of this person.')).toBeInTheDocument()
  })

  it('imports chosen photos and marks those already imported', async () => {
    let imported: unknown
    let page1 = [photo('a1'), photo('a2', { mediaId: 31 }), photo('a3')]
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': [200, { configured: true, link }],
      'GET /api/persons/7/immich/assets': () => [200, { photos: page1, page: 1, hasNext: true, total: 30 }],
      'POST /api/persons/7/immich/import': (body) => {
        imported = body
        page1 = page1.map((p) => (p.id === 'a1' ? { ...p, mediaId: 40 } : p))
        return [
          200,
          {
            results: [
              { assetId: 'a1', mediaId: 40, created: true },
              { assetId: 'a3', created: false, code: 'immich_permission', permission: 'asset.download' },
            ],
          },
        ]
      },
    })
    const { container } = renderApp('/people/7')
    expect(await screen.findByText('30 photos in Immich')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Already imported: a2.jpg' })).toHaveAttribute('href', '/media/31')
    expect(screen.getByRole('button', { name: 'Import 0 photos' })).toBeDisabled()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByLabelText(/^a1\.jpg/))
    fireEvent.click(screen.getByLabelText(/^a3\.jpg/))
    expect(screen.getByRole('button', { name: 'Use as portrait' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Import 2 photos' }))

    expect(await screen.findByText('1 photo imported, with its face tags.')).toBeInTheDocument()
    expect(screen.getByText('1 photo could not be imported:')).toBeInTheDocument()
    expect(screen.getByText(/lacks the permission “asset.download”/)).toBeInTheDocument()
    expect(imported).toEqual({ assetIds: ['a1', 'a3'] })
    expect(await screen.findByRole('link', { name: 'Already imported: a1.jpg' })).toHaveAttribute('href', '/media/40')
    expect(screen.getByLabelText(/^a3\.jpg/)).toBeChecked()
    expect(screen.getByRole('navigation', { name: 'Pages of photos' })).toBeInTheDocument()
  })

  it('keeps the page working when Immich is down', async () => {
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': [200, { configured: true, link }],
      'GET /api/persons/7/immich/assets': [
        502,
        { error: 'the Immich server cannot be reached', code: 'immich_unreachable' },
      ],
    })
    renderApp('/people/7')
    expect(await screen.findByText(/Immich cannot be reached right now/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Anna Müller' })).toBeInTheDocument()
  })

  it('offers viewers the photos but no import', async () => {
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'viewer' } }],
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': [200, { configured: true, link }],
      'GET /api/persons/7/immich/assets': [200, { photos: [photo('a1')], page: 1, hasNext: false, total: 1 }],
    })
    renderApp('/people/7')
    expect(await screen.findByText('1 photo in Immich')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Import/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Change link' })).not.toBeInTheDocument()
  })
})
