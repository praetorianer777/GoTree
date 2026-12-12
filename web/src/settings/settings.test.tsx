import { fireEvent, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { ApiToken } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const token: ApiToken = {
  id: 1,
  name: 'Backup job',
  role: 'read',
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
        return [201, { ...token, id: 2, name: 'Voice diary', role: 'edit', token: 'gotree_secret' }]
      },
    })
    const { container } = renderApp('/settings')

    expect(await screen.findByText('Backup job')).toBeInTheDocument()
    expect(screen.getByText(/^Read only · created .* · not used yet · no end date$/)).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    fireEvent.change(within(dialog).getByLabelText(/^Name/), { target: { value: 'Voice diary' } })
    expect(within(dialog).getByLabelText('Read only')).toBeChecked()
    fireEvent.click(within(dialog).getByLabelText('Read and edit'))
    fireEvent.change(within(dialog).getByLabelText(/^Works until/), { target: { value: '2027-01-31' } })
    expect(await axeViolations(dialog)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))

    expect(await screen.findByRole('heading', { name: 'API token “Voice diary” is ready' })).toBeInTheDocument()
    expect(screen.getByLabelText('API token')).toHaveValue('gotree_secret')
    expect(sent).toEqual({ name: 'Voice diary', role: 'edit', expiresOn: '2027-01-31' })
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByLabelText('API token')).not.toBeInTheDocument()
  })

  it('offers viewers read tokens only', async () => {
    mockApi({
      'GET /api/auth/state': [200, { ...loggedInState, tree: { ...loggedInState.tree!, role: 'viewer' } }],
      'GET /api/tokens': [200, []],
    })
    renderApp('/settings')
    expect(await screen.findByText('0 API tokens')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '+ New API token' }))
    const dialog = screen.getByRole('dialog', { name: 'New API token' })
    expect(within(dialog).getByLabelText('Read only')).toBeChecked()
    expect(within(dialog).queryByLabelText('Read and edit')).not.toBeInTheDocument()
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
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'Revoke: Backup job' }))
    const dialog = screen.getByRole('dialog', { name: 'Revoke API token' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke' }))
    expect(await screen.findByText('revoked')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Revoke: Backup job' })).not.toBeInTheDocument()
  })
})
