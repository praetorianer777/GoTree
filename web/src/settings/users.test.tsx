import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Account, Member, UserSummary } from '../api/types'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'
import { presets } from './tokenScopes'

const account: Account = {
  id: 1,
  username: 'admin',
  displayName: 'Rosa Example',
  role: 'admin',
  kind: 'person',
  mustChangePassword: false,
  otherSessions: 2,
  activeTokens: 0,
}

const base = {
  role: 'user' as const,
  kind: 'person' as const,
  createdAt: '2026-11-01T10:00:00Z',
  lastLoginAt: null,
  disabledAt: null,
  mustChangePassword: false,
  pendingLink: null,
  trees: [],
}

const users: UserSummary[] = [
  {
    ...base,
    id: 1,
    username: 'admin',
    displayName: 'Rosa Example',
    role: 'admin',
    lastLoginAt: '2026-12-01T09:00:00Z',
    trees: [{ id: 1, name: 'Weber family', role: 'owner' }],
  },
  {
    ...base,
    id: 2,
    username: 'tom',
    displayName: 'Tom Example',
    pendingLink: { purpose: 'invite', expiresAt: '2026-12-20T00:00:00Z', expired: false },
    trees: [{ id: 1, name: 'Weber family', role: 'viewer' }],
  },
  {
    ...base,
    id: 3,
    username: 'diary',
    displayName: 'Voice diary',
    kind: 'service',
    trees: [{ id: 1, name: 'Weber family', role: 'editor' }],
  },
]

const members: Member[] = [
  { userId: 1, username: 'admin', displayName: 'Rosa Example', kind: 'person', role: 'owner', disabled: false },
  { userId: 2, username: 'tom', displayName: 'Tom Example', kind: 'person', role: 'viewer', disabled: false },
]

const routes = {
  'GET /api/account': [200, account] as [number, unknown],
  'GET /api/users': [200, users] as [number, unknown],
  'GET /api/trees/1/members': [200, members] as [number, unknown],
  'GET /api/tokens': [200, []] as [number, unknown],
}

describe('account settings', () => {
  it('changes the display name and the password and signs out elsewhere', async () => {
    const sent: Record<string, unknown> = {}
    mockApi({
      ...routes,
      'PATCH /api/account': (body) => {
        sent.name = body
        return [200, { ...account, displayName: 'Rosa E.' }]
      },
      'POST /api/account/password': (body) => {
        sent.password = body
        return [204]
      },
      'POST /api/account/sign-out-others': [200, { signedOut: 2 }],
    })
    const { container } = renderApp('/settings')
    const section = await screen.findByRole('region', { name: 'Account' })
    expect(await within(section).findByText('You are signed in as admin.')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.change(within(section).getByLabelText(/^Display name/), { target: { value: 'Rosa E.' } })
    fireEvent.click(within(section).getByRole('button', { name: 'Save name' }))
    expect(await within(section).findByText('Saved.')).toBeInTheDocument()
    expect(sent.name).toEqual({ displayName: 'Rosa E.' })

    const form = within(section).getByRole('form', { name: 'Change password' })
    fireEvent.change(within(form).getByLabelText('Current password'), { target: { value: 'old-secret-1' } })
    fireEvent.change(within(form).getByLabelText(/^New password/), { target: { value: 'new-secret-12' } })
    fireEvent.change(within(form).getByLabelText('Repeat password'), { target: { value: 'different-12' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Change password' }))
    expect(await within(form).findByText('The passwords do not match.')).toBeInTheDocument()
    fireEvent.change(within(form).getByLabelText('Repeat password'), { target: { value: 'new-secret-12' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Change password' }))
    expect(await within(form).findByText('Your password was changed.')).toBeInTheDocument()
    expect(sent.password).toEqual({ currentPassword: 'old-secret-1', newPassword: 'new-secret-12' })

    expect(within(section).getByText('You are also signed in on 2 other browsers or devices.')).toBeInTheDocument()
    fireEvent.click(within(section).getByRole('button', { name: 'Sign out everywhere else' }))
    expect(await within(section).findByText('Signed out of 2 other sessions.')).toBeInTheDocument()
  })

  it('keeps API tokens after a password change and offers to revoke them', async () => {
    let revoked = false
    mockApi({
      ...routes,
      'GET /api/account': () => [200, { ...account, activeTokens: revoked ? 0 : 2 }],
      'POST /api/account/password': [204],
      'POST /api/account/revoke-tokens': () => {
        revoked = true
        return [200, { revoked: 2 }]
      },
    })
    renderApp('/settings')
    const section = await screen.findByRole('region', { name: 'Account' })
    expect(await within(section).findByText('2 of your API tokens still work, in this or another tree.')).toBeInTheDocument()
    const form = within(section).getByRole('form', { name: 'Change password' })
    fireEvent.change(within(form).getByLabelText('Current password'), { target: { value: 'old-secret-1' } })
    fireEvent.change(within(form).getByLabelText(/^New password/), { target: { value: 'new-secret-12' } })
    fireEvent.change(within(form).getByLabelText('Repeat password'), { target: { value: 'new-secret-12' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Change password' }))
    expect(await within(form).findByText(/Your API tokens still work/)).toBeInTheDocument()

    fireEvent.click(within(section).getByRole('button', { name: 'Revoke all my API tokens' }))
    const dialog = screen.getByRole('dialog', { name: 'Revoke all API tokens' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke all my API tokens' }))
    expect(await within(section).findByText('Revoked 2 API tokens.')).toBeInTheDocument()
    expect(await within(section).findByText('You have no API tokens that still work.')).toBeInTheDocument()
  })

  it('shows a wrong current password at its field', async () => {
    mockApi({
      ...routes,
      'POST /api/account/password': [
        422,
        { error: 'invalid input', fields: { currentPassword: 'is not your current password' } },
      ],
    })
    renderApp('/settings')
    const form = await screen.findByRole('form', { name: 'Change password' })
    fireEvent.change(within(form).getByLabelText('Current password'), { target: { value: 'wrong-one-1' } })
    fireEvent.change(within(form).getByLabelText(/^New password/), { target: { value: 'new-secret-12' } })
    fireEvent.change(within(form).getByLabelText('Repeat password'), { target: { value: 'new-secret-12' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Change password' }))
    expect(await within(form).findByText('is not your current password')).toBeInTheDocument()
  })
})

describe('users', () => {
  it('lists people and service accounts apart', async () => {
    mockApi(routes)
    const { container } = renderApp('/settings')
    const section = await screen.findByRole('region', { name: 'Users' })
    const people = await within(section).findByRole('list', { name: 'People' })
    expect(within(people).getAllByRole('listitem')).toHaveLength(2)
    expect(within(people).getByText('Invited')).toBeInTheDocument()
    expect(within(people).getByText('Administrator')).toBeInTheDocument()
    expect(within(people).getAllByText('Weber family: Viewer')).toHaveLength(1)
    const services = within(section).getByRole('list', { name: 'Service accounts' })
    expect(within(services).getByText('Voice diary')).toBeInTheDocument()
    expect(within(services).getByRole('button', { name: 'API tokens: diary' })).toBeInTheDocument()
    // Nobody disables or deletes themselves.
    expect(within(section).queryByRole('button', { name: 'Delete: admin' })).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('invites a user and shows the link once', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'POST /api/users': (body) => {
        sent = body
        return [
          201,
          {
            user: { ...base, id: 4, username: 'mia' },
            link: { token: 'tok123', purpose: 'invite', expiresAt: '2026-12-21T00:00:00Z' },
          },
        ]
      },
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: '+ New user' }))
    const dialog = screen.getByRole('dialog', { name: 'New user' })
    fireEvent.change(within(dialog).getByLabelText(/^Username/), { target: { value: 'mia' } })
    fireEvent.change(within(dialog).getByLabelText('Display name'), { target: { value: 'Mia Example' } })
    expect(within(dialog).getByLabelText('Send an invitation link')).toBeChecked()
    expect(within(dialog).getByLabelText('Access to Weber family')).toHaveValue('editor')
    expect(await axeViolations(dialog)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create/ }))

    expect(await screen.findByRole('heading', { name: 'Invitation for mia' })).toBeInTheDocument()
    expect(screen.getByLabelText('Link')).toHaveValue('http://localhost:3000/set-password/tok123')
    expect(sent).toEqual({
      username: 'mia',
      displayName: 'Mia Example',
      kind: 'person',
      role: 'user',
      password: '',
      invite: true,
      treeRole: 'editor',
    })
  })

  it('creates a service account without password and opens its tokens', async () => {
    let sent: unknown
    const svc = {
      ...base,
      id: 5,
      username: 'scanner',
      kind: 'service' as const,
      trees: [{ id: 1, name: 'Weber family', role: 'viewer' as const }],
    }
    mockApi({
      ...routes,
      'POST /api/users': (body) => {
        sent = body
        return [201, { user: svc }]
      },
      'GET /api/users/5/tokens': [200, []],
      'POST /api/users/5/tokens': (body) => {
        sent = body
        return [
          201,
          {
            id: 9,
            name: 'Phone',
            scopes: ['persons:read'],
            private: true,
            ownContentOnly: false,
            createdAt: '2026-12-14T00:00:00Z',
            expiresAt: null,
            lastUsedAt: null,
            revokedAt: null,
            token: 'gotree_svc',
            treeId: 1,
            treeName: 'Weber family',
          },
        ]
      },
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: '+ New service account' }))
    let dialog = screen.getByRole('dialog', { name: 'New service account' })
    expect(within(dialog).queryByLabelText('Send an invitation link')).not.toBeInTheDocument()
    expect(within(dialog).queryByRole('option', { name: 'Owner' })).not.toBeInTheDocument()
    fireEvent.change(within(dialog).getByLabelText(/^Username/), { target: { value: 'scanner' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create/ }))
    await waitFor(() =>
      expect(sent).toMatchObject({ kind: 'service', password: '', invite: false, treeRole: 'viewer' }),
    )

    dialog = await screen.findByRole('dialog', { name: 'API tokens of scanner' })
    expect(within(dialog).queryByLabelText('Edit everything')).not.toBeInTheDocument()
    fireEvent.change(within(dialog).getByLabelText(/^Name/), { target: { value: 'Phone' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))
    expect(await within(dialog).findByLabelText('API token')).toHaveValue('gotree_svc')
    expect(sent).toEqual({ ...presets.read, name: 'Phone', expiresOn: '', treeId: 1 })
  })

  it('disables an account after asking and reports a refused guard', async () => {
    let patched: unknown
    mockApi({
      ...routes,
      'PATCH /api/users/2': (body) => {
        patched = body
        return [200, { ...users[1], disabledAt: '2026-12-14T00:00:00Z' }]
      },
      'DELETE /api/users/3': [409, { error: 'a tree needs an owner; make someone else owner first' }],
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'Disable: tom' }))
    let dialog = screen.getByRole('dialog', { name: 'Disable account' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Disable' }))
    await waitFor(() => expect(patched).toEqual({ disabled: true }))

    fireEvent.click(screen.getByRole('button', { name: 'Delete: diary' }))
    dialog = screen.getByRole('dialog', { name: 'Delete account' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'a tree needs an owner; make someone else owner first',
    )
  })

  it('resets a password with a temporary one', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'POST /api/users/2/password': (body) => {
        sent = body
        return [200, { revokedTokens: 1 }]
      },
    })
    renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'Reset password: tom' }))
    const dialog = screen.getByRole('dialog', { name: 'Reset the password of tom' })
    expect(within(dialog).getByText(/their API tokens are revoked/)).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Send a reset link')).toBeChecked()
    fireEvent.click(within(dialog).getByLabelText('Set a temporary password'))
    fireEvent.change(within(dialog).getByLabelText(/^Temporary password/), { target: { value: 'temporary-12' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Reset password/ }))
    await waitFor(() => expect(sent).toEqual({ password: 'temporary-12' }))
    expect(await screen.findByText('The password was reset and 1 API token revoked.')).toBeInTheDocument()
  })

  it("shows a person's API tokens and revokes one", async () => {
    let revoked = false
    const personal = {
      id: 7,
      name: 'Backup script',
      scopes: ['persons:read'],
      private: true,
      ownContentOnly: false,
      createdAt: '2026-12-01T00:00:00Z',
      expiresAt: null,
      lastUsedAt: null,
      treeId: 1,
      treeName: 'Weber family',
    }
    mockApi({
      ...routes,
      'GET /api/users/2/tokens': () => [200, [{ ...personal, revokedAt: revoked ? '2026-12-14T00:00:00Z' : null }]],
      'DELETE /api/users/2/tokens/7': () => {
        revoked = true
        return [204]
      },
    })
    const { container } = renderApp('/settings')
    fireEvent.click(await screen.findByRole('button', { name: 'API tokens: tom' }))
    const dialog = screen.getByRole('dialog', { name: 'API tokens of Tom Example' })
    expect(await within(dialog).findByText('Backup script')).toBeInTheDocument()
    expect(within(dialog).queryByRole('button', { name: /Create token/ })).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke: Backup script' }))
    expect(await within(dialog).findByText('revoked')).toBeInTheDocument()
  })
})

describe('tree members', () => {
  it('changes a role and adds a member', async () => {
    const sent: unknown[] = []
    mockApi({
      ...routes,
      'PATCH /api/trees/1/members/2': (body) => {
        sent.push(body)
        return [200, { ...members[1], role: 'editor' }]
      },
      'POST /api/trees/1/members': (body) => {
        sent.push(body)
        return [201, members[1]]
      },
    })
    const { container } = renderApp('/settings')
    const section = await screen.findByRole('region', { name: 'Members of Weber family' })
    fireEvent.change(await within(section).findByLabelText('Role of Tom Example'), { target: { value: 'editor' } })
    fireEvent.change(within(section).getByLabelText(/^Username/), { target: { value: 'mia' } })
    fireEvent.click(within(section).getByRole('button', { name: 'Add member' }))
    await waitFor(() => expect(sent).toEqual([{ role: 'editor' }, { username: 'mia', role: 'viewer' }]))
    expect(await axeViolations(container)).toEqual([])
  })

  it('is not shown to viewers, nor are users to non-admins', async () => {
    mockApi({
      ...routes,
      'GET /api/auth/state': [
        200,
        {
          ...loggedInState,
          user: { ...loggedInState.user!, role: 'user' },
          tree: { ...loggedInState.tree!, role: 'viewer' },
        },
      ],
    })
    renderApp('/settings')
    expect(await screen.findByRole('region', { name: 'Account' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: /Members of/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Users' })).not.toBeInTheDocument()
  })
})

describe('password pages', () => {
  it('chooses a password through an invitation link', async () => {
    let sent: unknown
    mockApi({
      'GET /api/auth/state': [200, { setupRequired: false, user: null, tree: null }],
      'GET /api/auth/links/abc': [200, { purpose: 'invite', username: 'mia', displayName: 'Mia' }],
      'POST /api/auth/links/abc': (body) => {
        sent = body
        return [200, loggedInState]
      },
    })
    const { container } = renderApp('/set-password/abc')
    expect(await screen.findByRole('heading', { name: 'Welcome to GoTree' })).toBeInTheDocument()
    expect(screen.getByLabelText('Username')).toHaveValue('mia')
    expect(await axeViolations(container)).toEqual([])
    fireEvent.change(screen.getByLabelText(/^New password/), { target: { value: 'my-own-secret' } })
    fireEvent.change(screen.getByLabelText('Repeat password'), { target: { value: 'my-own-secret' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save password and sign in' }))
    await waitFor(() => expect(sent).toEqual({ password: 'my-own-secret' }))
  })

  it('explains a link that no longer works', async () => {
    mockApi({ 'GET /api/auth/links/old': [404, { error: 'this link is invalid, used or expired' }] })
    renderApp('/set-password/old')
    expect(await screen.findByRole('heading', { name: 'This link does not work' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go to sign in' })).toBeInTheDocument()
  })

  it('asks for an own password after a temporary one', async () => {
    mockApi({ 'GET /api/auth/state': [200, { ...loggedInState, passwordChangeRequired: true }] })
    const { container } = renderApp('/')
    expect(await screen.findByRole('heading', { name: 'Choose your own password' })).toBeInTheDocument()
    expect(screen.getByLabelText('Current password')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })
})
