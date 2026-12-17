import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { shareApi } from '../api/endpoints'
import type { ImmichCandidate, ImmichPhoto, ImmichSettings, Media, PersonDetail } from '../api/types'
import { Avatar } from '../media/Avatar'
import { PortraitSrcContext } from '../media/portraitSrc'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const settings: ImmichSettings = {
  configured: true,
  canManage: true,
  canChangeUrl: true,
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
  linked: false,
  ...extra,
})

const link = { personId: 7, immichPersonId: 'imm-anna', immichName: 'Anna Müller', createdAt: '' }

describe('Immich settings', () => {
  it('saves the address and a key, which is never shown', async () => {
    let sent: unknown
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': () => [
        200,
        sent ? settings : { ...settings, configured: false, url: undefined, keyHint: undefined },
      ],
      'PUT /api/immich/settings': (body) => {
        sent = body
        return [200, settings]
      },
    })
    const { container } = renderApp('/settings/apps')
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
    renderApp('/settings/apps')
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
    renderApp('/settings/apps')
    fireEvent.click(await screen.findByRole('button', { name: 'Test connection' }))
    expect(await screen.findByText('Immich rejected the API key. Enter a valid key in Settings.')).toBeInTheDocument()
  })

  it('shows only the state to those who may not change it', async () => {
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'editor' } }],
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [200, { ...settings, canManage: false, url: undefined, keyHint: undefined }],
    })
    renderApp('/settings/apps')
    expect(await screen.findByText(/Immich is set up for this tree/)).toBeInTheDocument()
    expect(screen.queryByLabelText(/^Immich address/)).not.toBeInTheDocument()
  })

  it('lets owners who are no admin replace the key but not the address', async () => {
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [200, { ...settings, canChangeUrl: false }],
    })
    renderApp('/settings/apps')
    const url = await screen.findByLabelText(/^Immich address/)
    expect(url).toHaveAttribute('readonly')
    expect(screen.getByText(/Only an administrator can change the address/)).toBeInTheDocument()
    expect(screen.getByLabelText(/^API key/)).not.toHaveAttribute('readonly')
  })

  it('asks owners who are no admin to have an admin set up the address', async () => {
    mockApi({
      'GET /api/tokens': [200, []],
      'GET /api/immich/settings': [
        200,
        { ...settings, configured: false, canChangeUrl: false, url: undefined, keyHint: undefined },
      ],
    })
    renderApp('/settings/apps')
    expect(await screen.findByText(/Ask an administrator to enter its address/)).toBeInTheDocument()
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

  it('links chosen photos by default and keeps copies on request', async () => {
    const sent: unknown[] = []
    let page1 = [photo('a1'), photo('a2', { mediaId: 31, linked: true }), photo('a3'), photo('a4', { mediaId: 32 })]
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/persons/7/immich': [200, { configured: true, link }],
      'GET /api/persons/7/immich/assets': () => [200, { photos: page1, page: 1, hasNext: true, total: 4 }],
      'POST /api/persons/7/immich/add': (body) => {
        sent.push(body)
        const copy = (body as { copy: boolean }).copy
        page1 = page1.map((p) => (p.id === 'a1' ? { ...p, mediaId: 40, linked: !copy } : p))
        return [
          200,
          {
            results: [
              { assetId: 'a1', mediaId: 40, created: true, linked: !copy, preview: copy },
              { assetId: 'a3', created: false, linked: false, code: 'immich_permission', permission: 'asset.download' },
            ],
          },
        ]
      },
    })
    const { container } = renderApp('/people/7')
    expect(await screen.findByText('More than 4 photos in Immich')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Linked in GoTree: a2.jpg' })).toHaveAttribute('href', '/media/31')
    expect(screen.getByRole('link', { name: 'Copy in GoTree: a4.jpg' })).toHaveAttribute('href', '/media/32')
    expect(screen.getByRole('button', { name: 'Add 0 photos to this person' })).toBeDisabled()
    expect(screen.getByRole('checkbox', { name: 'Keep a copy in GoTree' })).not.toBeChecked()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByLabelText(/^a1\.jpg/))
    fireEvent.click(screen.getByLabelText(/^a3\.jpg/))
    expect(screen.getByRole('button', { name: 'Use as portrait' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Add 2 photos to this person' }))

    expect(await screen.findByText(/^1 photo linked, with its face tags/)).toBeInTheDocument()
    expect(screen.getByText('1 photo could not be added:')).toBeInTheDocument()
    expect(screen.getByText(/lacks the permission “asset.download”/)).toBeInTheDocument()
    expect(sent[0]).toEqual({ assetIds: ['a1', 'a3'], copy: false })
    expect(await screen.findByRole('link', { name: 'Linked in GoTree: a1.jpg' })).toHaveAttribute('href', '/media/40')
    expect(screen.getByLabelText(/^a3\.jpg/)).toBeChecked()
    expect(screen.getByRole('navigation', { name: 'Pages of photos' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('checkbox', { name: 'Keep a copy in GoTree' }))
    fireEvent.click(screen.getByRole('button', { name: 'Add 1 photo to this person' }))
    expect(
      await screen.findByText(/^1 photo copied into GoTree, with its face tags\. Where the original/),
    ).toBeInTheDocument()
    expect(sent[1]).toEqual({ assetIds: ['a3'], copy: true })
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
    expect(screen.queryByRole('button', { name: /^Add/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Change link' })).not.toBeInTheDocument()
  })
})

const linkedPhoto: Media = {
  id: 40,
  kind: 'image',
  mime: 'image/jpeg',
  title: 'beach',
  width: 400,
  height: 300,
  storage: 'immich',
  immichAssetId: 'aaaaaaaa-0000-4000-8000-000000000001',
  size: 0,
  originalName: 'beach.heic',
  date: '',
  description: '',
  transcript: '',
  takenAt: '2001-07-14 12:00:00',
  lat: null,
  lng: null,
  links: [{ entityType: 'person', entityId: 7, label: 'Anna Müller', personId: 7 }],
  regions: [],
  voices: [],
  segmentCount: 0,
}

describe('Photos linked from Immich', () => {
  it('says the photo stays in Immich and keeps a copy on request', async () => {
    let copied = false
    mockApi({
      'GET /api/media/40': () => [200, copied ? { ...linkedPhoto, storage: 'file' } : linkedPhoto],
      'POST /api/immich/media/40/copy': () => {
        copied = true
        return [200, { media: { ...linkedPhoto, storage: 'file' }, preview: false }]
      },
    })
    const { container } = renderApp('/media/40')
    expect(await screen.findByText(/^Linked from Immich: GoTree keeps only a reference/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Unlink photo' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
    fireEvent.click(screen.getByRole('button', { name: 'Keep a copy in GoTree' }))
    expect(await screen.findByText(/^A copy is now kept in GoTree/)).toBeInTheDocument()
    expect(screen.queryByText(/^Linked from Immich: GoTree keeps/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete file' })).toBeInTheDocument()
  })

  it('shows a placeholder when Immich cannot give the photo, and offers to unlink', async () => {
    let deleted = false
    mockApi({
      'GET /api/media/40': [200, linkedPhoto],
      'DELETE /api/media/40': () => {
        deleted = true
        return [204, null]
      },
    })
    const { container } = renderApp('/media/40')
    await screen.findByText(/^Linked from Immich: GoTree keeps/)
    fireEvent.error(container.querySelector('img[src^="/api/media/40/thumb?size=1024"]')!)
    expect(await screen.findByText('Not available in Immich right now')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    const again = container.querySelector('img[src="/api/media/40/thumb?size=1024&retry=1"]')
    expect(again).not.toBeNull()
    fireEvent.error(again!)
    const note = await screen.findByText('Not available in Immich right now')
    fireEvent.click(within(note.parentElement!).getByRole('button', { name: 'Unlink photo' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/Nothing is deleted in Immich/)).toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Unlink photo' }))
    await vi.waitFor(() => expect(deleted).toBe(true))
  })

  it('marks linked photos in galleries and replaces a missing thumbnail with a note', async () => {
    mockApi({
      'GET /api/persons/7': [200, anna],
      'GET /api/media': [
        200,
        [{ id: 40, kind: 'image', mime: 'image/jpeg', title: 'beach', width: 400, height: 300, storage: 'immich' }],
      ],
    })
    const { container } = renderApp('/people/7')
    const tile = await screen.findByRole('link', { name: /beach/ })
    expect(within(tile).getByText('Linked from Immich')).toBeInTheDocument()
    fireEvent.error(container.querySelector('img[src="/api/media/40/thumb?size=256"]')!)
    expect(await within(tile).findByText('Not available in Immich right now')).toBeInTheDocument()
  })

  it('replaces a missing face crop on the media page with a marked placeholder', async () => {
    const region = { id: 3, person: null, name: 'Anna', x: 0.1, y: 0.1, w: 0.2, h: 0.2, source: 'immich' as const }
    mockApi({ 'GET /api/media/40': [200, { ...linkedPhoto, regions: [region] }] })
    const { container } = renderApp('/media/40')
    const crop = await vi.waitFor(() => {
      const img = container.querySelector('img[src="/api/media/40/thumb?size=128&region=3"]')
      expect(img).not.toBeNull()
      return img!
    })
    fireEvent.error(crop)
    const mark = await vi.waitFor(() => {
      const el = container.querySelector('[data-thumb-unavailable]')
      expect(el).not.toBeNull()
      return el as HTMLElement
    })
    expect(mark).toHaveAttribute('title', 'Not available in Immich right now')
    expect(within(mark).getByText('Not available in Immich right now')).toHaveClass('sr-only')
    expect(container.querySelector('img[src*="region=3"]')).toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('replaces a missing heirloom thumbnail in the list with a marked placeholder', async () => {
    mockApi({
      'GET /api/heirlooms': [
        200,
        [
          {
            id: 1,
            name: 'Pocket watch',
            kind: 'other',
            madeDate: '',
            holder: null,
            photoId: 40,
            photoStorage: 'immich',
          },
          { id: 2, name: 'Quilt', kind: 'textile', madeDate: '', holder: null, photoId: 41, photoStorage: 'file' },
        ],
      ],
    })
    const { container } = renderApp('/heirlooms')
    const watch = await screen.findByRole('link', { name: /Pocket watch/ })
    const quilt = screen.getByRole('link', { name: /Quilt/ })
    fireEvent.error(watch.querySelector('img')!)
    fireEvent.error(quilt.querySelector('img')!)
    expect(await within(watch).findByTitle('Not available in Immich right now')).toBeInTheDocument()
    expect(within(quilt).getByTitle('Preview not available')).toBeInTheDocument()
    expect(container.querySelectorAll('img[src^="/api/media/"]')).toHaveLength(0)
  })

  it('falls back to initials when a portrait cannot be loaded, and loads it from the share link there', async () => {
    const person = {
      id: 7,
      givenNames: 'Anna',
      surname: 'Müller',
      sex: 'F' as const,
      portrait: { mediaId: 40, regionId: 3 },
    }
    const { container, rerender } = render(<Avatar person={person} size={40} />)
    const img = container.querySelector('img')!
    expect(img).toHaveAttribute('src', '/api/media/40/thumb?size=128&region=3')
    fireEvent.error(img)
    expect(container.querySelector('img')).toBeNull()
    expect(container).toHaveTextContent('AM')
    rerender(
      <PortraitSrcContext.Provider value={(id, _p, size) => shareApi('tok').portraitUrl(id ?? 0, size)}>
        <Avatar person={person} size={96} />
      </PortraitSrcContext.Provider>,
    )
    expect(container.querySelector('img')).toHaveAttribute('src', '/api/share/tok/persons/7/portrait?size=256')
  })
})
