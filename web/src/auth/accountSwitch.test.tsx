import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { loggedInState, renderApp } from '../test/render'

const personA = {
  id: 42,
  givenNames: 'SecretOfA',
  surname: 'Weber',
  sex: 'U',
  birthDate: '',
  deathDate: '',
  living: true,
  portrait: null,
}

const userB = {
  ...loggedInState,
  user: { ...loggedInState.user!, id: 2, username: 'bob' },
  tree: { id: 2, name: 'Other tree', role: 'viewer' as const },
}

const json = (status: number, body: unknown) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

/**
 * A is on the people list, A's session expires, B signs in on the same tab
 * and opens People. `bReply` decides what B's own data requests get.
 */
async function switchAccounts(bReply: () => Promise<Response>) {
  let phase: 'a' | 'expired' | 'b' = 'a'
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), 'http://localhost')
      const key = `${init?.method ?? 'GET'} ${url.pathname}`
      if (key === 'GET /api/health') return json(200, { status: 'ok', version: '1', database: 'ok' })
      if (key === 'GET /api/auth/state') {
        if (phase === 'a') return json(200, loggedInState)
        if (phase === 'expired') return json(200, { setupRequired: false, user: null, tree: null })
        return json(200, userB)
      }
      if (key === 'POST /api/auth/login') {
        phase = 'b'
        return Promise.resolve(new Response(null, { status: 204 }))
      }
      if (phase === 'expired') return json(401, { error: 'not logged in' })
      if (phase === 'b') return bReply()
      if (key === 'GET /api/persons') return json(200, { items: [personA], total: 1 })
      return json(404, { error: 'not found' })
    }),
  )
  const user = userEvent.setup()
  renderApp('/people')
  expect(await screen.findByText(/SecretOfA/)).toBeInTheDocument()

  phase = 'expired'
  await user.click(screen.getByRole('link', { name: 'Home' }))
  await screen.findByRole('button', { name: 'Sign in' })

  await user.type(screen.getByLabelText('Username'), 'bob')
  await user.type(screen.getByLabelText('Password'), 'bobs password')
  await user.click(screen.getByRole('button', { name: 'Sign in' }))
  await screen.findByRole('navigation', { name: 'Main navigation' })
  await user.click(screen.getByRole('link', { name: 'People' }))
}

describe('account switch after an expired session', () => {
  it('does not show the previous user\'s cached people while the next user\'s request is pending', async () => {
    await switchAccounts(() => new Promise<Response>(() => {}))
    expect(screen.queryByText(/SecretOfA/)).toBeNull()
  })

  it('does not show the previous user\'s people when the next user\'s request fails', async () => {
    await switchAccounts(() => json(403, { error: 'you are not a member of any tree' }))
    await new Promise((r) => setTimeout(r, 200))
    expect(screen.queryByText(/SecretOfA/)).toBeNull()
  })
})
