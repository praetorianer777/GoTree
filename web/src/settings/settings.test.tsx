import { fireEvent, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { ApiToken } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'
import { presets } from './tokenScopes'

const token: ApiToken = {
  id: 1,
  name: 'Backup job',
  ...presets.read,
  createdAt: '2026-10-06T08:00:00Z',
  expiresAt: null,
  lastUsedAt: null,
  revokedAt: null,
}

describe('API tokens', () => {
  it('creates a token, shows it once and lists the others', async () => {
    let sent: unknown
    mockApi({
      'GET /api/tokens': [200, [token]],
      'POST /api/tokens': (body) => {
        sent = body
        return [201, { ...token, id: 2, name: 'Voice diary', ...presets.companion, token: 'gotree_secret' }]
      },
    })
    const { container } = renderApp('/settings/apps')

    expect(await screen.findByText('Backup job')).toBeInTheDocument()
    expect(screen.getByText('Read everything')).toBeInTheDocument()
    expect(screen.getByText(/^created .* · not used yet · no end date$/)).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    fireEvent.change(within(dialog).getByLabelText(/^Name/), { target: { value: 'Voice diary' } })
    expect(within(dialog).getByLabelText('Read everything')).toBeChecked()
    fireEvent.click(within(dialog).getByLabelText('Companion app: stories and recordings'))
    fireEvent.change(within(dialog).getByLabelText(/^Works until/), { target: { value: '2027-01-31' } })
    fireEvent.change(within(dialog).getByLabelText(/^Your password/), { target: { value: 'correct horse battery' } })
    expect(await axeViolations(dialog)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))

    expect(await screen.findByRole('heading', { name: 'API token “Voice diary” is ready' })).toBeInTheDocument()
    expect(screen.getByLabelText('API token')).toHaveValue('gotree_secret')
    expect(sent).toEqual({
      name: 'Voice diary',
      scopes: ['stories:write', 'media:write', 'persons:read', 'tree:read'],
      private: false,
      ownContentOnly: true,
      expiresOn: '2027-01-31',
      currentPassword: 'correct horse battery',
    })
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByLabelText('API token')).not.toBeInTheDocument()
  })

  it('builds custom scopes and lists them', async () => {
    let sent: unknown
    mockApi({
      'GET /api/tokens': [
        200,
        [{ ...token, scopes: ['persons:read', 'stories:write'], private: false, ownContentOnly: true }],
      ],
      'POST /api/tokens': (body) => {
        sent = body
        return [201, { ...token, id: 2, token: 'gotree_secret' }]
      },
    })
    const { container } = renderApp('/settings/apps')
    expect(await screen.findByText('People: Read, Stories: Read and edit, only its own content')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    fireEvent.change(within(dialog).getByLabelText(/^Name/), { target: { value: 'Importer' } })
    fireEvent.click(within(dialog).getByLabelText('Custom'))
    expect(within(dialog).getByLabelText(/^Only its own content/)).toBeDisabled()
    expect(within(dialog).queryByLabelText(/^Change log/)).not.toBeInTheDocument()
    const others = ['Families', 'Events', 'Places', 'Sources', 'Stories', 'Media', 'Heirlooms', 'Research', 'Tree']
    for (const area of [...others, 'Export']) {
      fireEvent.change(within(dialog).getByLabelText(new RegExp(`^${area}`)), { target: { value: 'none' } })
    }
    fireEvent.change(within(dialog).getByLabelText(/^Import/), { target: { value: 'write' } })
    fireEvent.click(within(dialog).getByLabelText(/^Private data/))
    expect(await axeViolations(container)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))
    expect(await screen.findByLabelText('API token')).toHaveValue('gotree_secret')
    expect(sent).toEqual({
      name: 'Importer',
      scopes: ['persons:read', 'import:write'],
      private: false,
      ownContentOnly: false,
      expiresOn: '',
      currentPassword: '',
    })
  })

  it('shows a wrong password at the password field', async () => {
    mockApi({
      'GET /api/tokens': [200, []],
      'POST /api/tokens': [422, { error: 'invalid input', fields: { currentPassword: 'is not your current password' } }],
    })
    renderApp('/settings/apps')
    fireEvent.click(await screen.findByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    fireEvent.change(within(dialog).getByLabelText(/^Name/), { target: { value: 'Script' } })
    fireEvent.change(within(dialog).getByLabelText(/^Your password/), { target: { value: 'wrong' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))
    expect(await within(dialog).findByText('is not your current password')).toBeInTheDocument()
  })

  it('offers viewers read tokens only', async () => {
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'viewer' } }],
      'GET /api/tokens': [200, []],
    })
    renderApp('/settings/apps')
    expect(await screen.findByText('0 API tokens')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    expect(within(dialog).getByLabelText('Read everything')).toBeChecked()
    expect(within(dialog).queryByLabelText('Edit everything')).not.toBeInTheDocument()
    expect(within(dialog).queryByLabelText('Companion app: stories and recordings')).not.toBeInTheDocument()
    fireEvent.click(within(dialog).getByLabelText('Custom'))
    expect(within(within(dialog).getByLabelText(/^Stories/)).queryByRole('option', { name: 'Read and edit' })).toBeNull()
    expect(within(dialog).queryByLabelText(/^Import/)).toHaveTextContent('No access')
  })

  it('revokes a token after confirming', async () => {
    let revoked = false
    mockApi({
      'GET /api/tokens': () => [200, [revoked ? { ...token, revokedAt: '2026-10-07T08:00:00Z' } : token]],
      'DELETE /api/tokens/1': () => {
        revoked = true
        return [204]
      },
    })
    renderApp('/settings/apps')
    fireEvent.click(await screen.findByRole('button', { name: 'Revoke: Backup job' }))
    const dialog = screen.getByRole('dialog', { name: 'Revoke API token' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke' }))
    expect(await screen.findByText('revoked')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Revoke: Backup job' })).not.toBeInTheDocument()
  })
})
