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
    id: 5,
    username: 'lena',
    displayName: 'Lena Example',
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

async function openMenu(name: string) {
  fireEvent.click(await screen.findByRole('button', { name: `More actions for ${name}` }))
  return screen.getByRole('menu', { name: `More actions for ${name}` })
}

describe('settings tabs', () => {
  it('opens the first tab and shows administrators every tab', async () => {
    mockApi(routes)
    const { container } = renderApp('/settings')
    const nav = await screen.findByRole('navigation', { name: 'Settings sections' })
    expect(within(nav).getAllByRole('link').map((l) => l.textContent)).toEqual([
      'My account',
      'Appearance',
      'People & access',
      'Apps & integrations',
      'Backup',
    ])
    expect(within(nav).getByRole('link', { name: 'My account' })).toHaveAttribute('aria-current', 'page')
    expect(await screen.findByRole('region', { name: 'Account' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'People & access' })).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(within(nav).getByRole('link', { name: 'Backup' }))
    expect(await screen.findByRole('link', { name: 'Download backup' })).toHaveAttribute('href', '/api/backup')
    expect(within(nav).getByRole('link', { name: 'Backup' })).toHaveAttribute('aria-current', 'page')
    expect(document.title).toBe('Backup · Settings · GoTree')
  })

  it('shows viewers only their own tabs and leads them away from the others', async () => {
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
    renderApp('/settings/people')
    const nav = await screen.findByRole('navigation', { name: 'Settings sections' })
    expect(within(nav).getAllByRole('link').map((l) => l.textContent)).toEqual([
      'My account',
      'Appearance',
      'Apps & integrations',
    ])
    expect(await screen.findByRole('region', { name: 'Account' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'People & access' })).not.toBeInTheDocument()
  })
})

describe('people & access', () => {
  it('lists every person once with their role in the tree', async () => {
    mockApi(routes)
    const { container } = renderApp('/settings/people')
    const section = await screen.findByRole('region', { name: 'People & access' })
    const people = await within(section).findByRole('list', { name: 'People' })
    const items = within(people).getAllByRole('listitem')
    expect(items).toHaveLength(3)
    expect(within(items[0]!).getByText('Administrator')).toBeInTheDocument()
    expect(within(items[1]!).getByText('Invited')).toBeInTheDocument()
    expect(within(people).getByLabelText('Role of Rosa Example')).toHaveValue('owner')
    expect(within(people).getByLabelText('Role of Tom Example')).toHaveValue('viewer')
    expect(within(people).getByLabelText('Role of Lena Example')).toHaveValue('')
    expect(within(people).getByLabelText('Role of Lena Example')).toHaveDisplayValue('No access')
    // Service accounts are apps, listed under Apps & integrations.
    expect(within(section).queryByText('Voice diary')).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    // Nobody disables or deletes themselves.
    const menu = await openMenu('Rosa Example')
    expect(within(menu).queryByRole('menuitem', { name: 'Delete' })).not.toBeInTheDocument()
    expect(within(menu).queryByRole('menuitem', { name: 'Disable' })).not.toBeInTheDocument()
    expect(within(menu).getByRole('menuitem', { name: 'Remove administrator' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('gives an account access, changes a role and removes it after asking', async () => {
    const sent: unknown[] = []
    mockApi({
      ...routes,
      'POST /api/trees/1/members': (body) => {
        sent.push(['add', body])
        return [201, members[1]]
      },
      'PATCH /api/trees/1/members/2': (body) => {
        sent.push(['role', body])
        return [200, members[1]]
      },
      'DELETE /api/trees/1/members/2': () => {
        sent.push(['remove'])
        return [204]
      },
    })
    renderApp('/settings/people')
    fireEvent.change(await screen.findByLabelText('Role of Lena Example'), { target: { value: 'editor' } })
    await waitFor(() => expect(sent).toEqual([['add', { username: 'lena', role: 'editor' }]]))
    fireEvent.change(screen.getByLabelText('Role of Tom Example'), { target: { value: 'editor' } })
    await waitFor(() => expect(sent).toHaveLength(2))
    expect(sent[1]).toEqual(['role', { role: 'editor' }])

    fireEvent.change(screen.getByLabelText('Role of Tom Example'), { target: { value: '' } })
    const dialog = screen.getByRole('dialog', { name: 'Remove from tree' })
    expect(dialog).toHaveTextContent('Remove Tom Example from Weber family?')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(sent).toHaveLength(3))
  })

  it('reports a refused guard from the role select', async () => {
    mockApi({
      ...routes,
      'PATCH /api/trees/1/members/1': [409, { error: 'a tree needs an owner; make someone else owner first' }],
    })
    renderApp('/settings/people')
    fireEvent.change(await screen.findByLabelText('Role of Rosa Example'), { target: { value: 'viewer' } })
    expect(await screen.findByRole('alert')).toHaveTextContent('a tree needs an owner')
  })

  it('asks for the password when the new account is an administrator', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'POST /api/users': (body) => {
        sent = body
        return [201, { user: { ...base, id: 4, username: 'mia', role: 'admin' }, link: { token: 't', purpose: 'invite', expiresAt: '' } }]
      },
    })
    renderApp('/settings/people')
    fireEvent.click(await screen.findByRole('button', { name: '+ Invite someone' }))
    const dialog = screen.getByRole('dialog', { name: 'Invite someone' })
    fireEvent.change(within(dialog).getByLabelText(/^Username/), { target: { value: 'mia' } })
    expect(within(dialog).queryByLabelText(/^Your password/)).not.toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('checkbox'))
    fireEvent.change(within(dialog).getByLabelText(/^Your password/), { target: { value: 'my-own-password' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create invitation/ }))
    await waitFor(() => expect(sent).toMatchObject({ role: 'admin', currentPassword: 'my-own-password' }))
  })

  it('invites someone with access to the tree and shows the link once', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'POST /api/users': (body) => {
        sent = body
        return [
          201,
          {
            user: { ...base, id: 4, username: 'mia', displayName: 'Mia Example' },
            link: { token: 'tok123', purpose: 'invite', expiresAt: '2026-12-21T00:00:00Z' },
          },
        ]
      },
    })
    renderApp('/settings/people')
    fireEvent.click(await screen.findByRole('button', { name: '+ Invite someone' }))
    const dialog = screen.getByRole('dialog', { name: 'Invite someone' })
    fireEvent.change(within(dialog).getByLabelText(/^Display name/), { target: { value: 'Mia Example' } })
    expect(within(dialog).getByLabelText(/^Username/)).toHaveValue('mia')
    expect(within(dialog).getByLabelText('Send an invitation link')).toBeChecked()
    expect(within(dialog).getByLabelText('Role in Weber family')).toHaveValue('editor')
    expect(await axeViolations(dialog)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create invitation/ }))

    expect(await within(dialog).findByRole('heading', { name: 'Invitation for Mia Example' })).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Link')).toHaveValue('http://localhost:3000/set-password/tok123')
    expect(sent).toEqual({
      username: 'mia',
      displayName: 'Mia Example',
      kind: 'person',
      role: 'user',
      password: '',
      invite: true,
      treeRole: 'editor',
    })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Done' }))
    expect(screen.queryByRole('dialog', { name: 'Invite someone' })).not.toBeInTheDocument()
  })

  it('creates an administrator with a suggested temporary password and shows it once', async () => {
    let sent: { password?: string } = {}
    mockApi({
      ...routes,
      'POST /api/users': (body) => {
        sent = body as typeof sent
        return [201, { user: { ...base, id: 4, username: 'max', role: 'admin', mustChangePassword: true } }]
      },
    })
    renderApp('/settings/people')
    fireEvent.click(await screen.findByRole('button', { name: '+ Invite someone' }))
    const dialog = screen.getByRole('dialog', { name: 'Invite someone' })
    fireEvent.change(within(dialog).getByLabelText(/^Username/), { target: { value: 'max' } })
    fireEvent.change(within(dialog).getByLabelText(/^Display name/), { target: { value: 'Someone Else' } })
    expect(within(dialog).getByLabelText(/^Username/)).toHaveValue('max')
    fireEvent.change(within(dialog).getByLabelText('Role in Weber family'), { target: { value: '' } })
    fireEvent.click(within(dialog).getByLabelText('Set a temporary password'))
    const password = (within(dialog).getByLabelText(/^Temporary password/) as HTMLInputElement).value
    expect(password).toMatch(/^[a-z2-9]{4}-[a-z2-9]{4}-[a-z2-9]{4}$/)
    fireEvent.click(within(dialog).getByLabelText(/^Administrator/))
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create account/ }))

    expect(await within(dialog).findByRole('heading', { name: 'Temporary password for max' })).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Temporary password')).toHaveValue(password)
    expect(sent).toMatchObject({ role: 'admin', invite: false, password, treeRole: '' })
  })

  it('disables an account after asking and reports a refused guard', async () => {
    let patched: unknown
    mockApi({
      ...routes,
      'PATCH /api/users/2': (body) => {
        patched = body
        return [200, { ...users[1], disabledAt: '2026-12-14T00:00:00Z' }]
      },
      'DELETE /api/users/5': [409, { error: 'a tree needs an owner; make someone else owner first' }],
    })
    renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'Disable' }))
    let dialog = screen.getByRole('dialog', { name: 'Disable account' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Disable' }))
    await waitFor(() => expect(patched).toEqual({ disabled: true }))

    fireEvent.click(within(await openMenu('Lena Example')).getByRole('menuitem', { name: 'Delete' }))
    dialog = screen.getByRole('dialog', { name: 'Delete account' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'a tree needs an owner; make someone else owner first',
    )
  })

  it('makes someone an administrator after asking', async () => {
    let patched: unknown
    mockApi({
      ...routes,
      'PATCH /api/users/2': (body) => {
        patched = body
        return [200, { ...users[1], role: 'admin' }]
      },
    })
    renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'Make administrator' }))
    const dialog = screen.getByRole('dialog', { name: 'Make administrator' })
    fireEvent.change(within(dialog).getByLabelText(/^Your password/), { target: { value: 'my-own-password' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Make administrator' }))
    await waitFor(() => expect(patched).toEqual({ role: 'admin', currentPassword: 'my-own-password' }))
  })

  it('asks for the password again before making someone an administrator', async () => {
    mockApi({
      ...routes,
      'PATCH /api/users/2': [422, { error: 'invalid input', fields: { currentPassword: 'is not your current password' } }],
    })
    renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'Make administrator' }))
    const dialog = screen.getByRole('dialog', { name: 'Make administrator' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Make administrator' }))
    expect(await within(dialog).findByText('is not your current password')).toBeInTheDocument()
    expect(within(dialog).queryByRole('alert')).not.toBeInTheDocument()
  })

  it('resets a password with a temporary one and shows it once', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'POST /api/users/2/password': (body) => {
        sent = body
        return [200, { revokedTokens: 1 }]
      },
    })
    renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'Reset password' }))
    const dialog = screen.getByRole('dialog', { name: 'Reset the password of tom' })
    expect(within(dialog).getByText(/their API tokens are revoked/)).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Send a reset link')).toBeChecked()
    fireEvent.click(within(dialog).getByLabelText('Set a temporary password'))
    fireEvent.change(within(dialog).getByLabelText(/^Temporary password/), { target: { value: 'temporary-12' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Reset password/ }))
    await waitFor(() => expect(sent).toEqual({ password: 'temporary-12' }))
    expect(await within(dialog).findByText('The password was reset and 1 API token revoked.')).toBeInTheDocument()
    expect(within(dialog).getByLabelText('Temporary password')).toHaveValue('temporary-12')
  })

  it('tells the admin which share links and calendar addresses a reset leaves working', async () => {
    mockApi({
      ...routes,
      'POST /api/users/2/password': () => [200, { revokedTokens: 0, shareLinks: 2, calendarFeeds: 1 }],
    })
    renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'Reset password' }))
    const dialog = screen.getByRole('dialog', { name: 'Reset the password of tom' })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Reset password/ }))
    expect(await within(dialog).findByText(/They created 2 share links and 1 calendar address that still work/)).toBeInTheDocument()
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
    const { container } = renderApp('/settings/people')
    fireEvent.click(within(await openMenu('Tom Example')).getByRole('menuitem', { name: 'API tokens' }))
    const dialog = screen.getByRole('dialog', { name: 'API tokens of Tom Example' })
    expect(await within(dialog).findByText('Backup script')).toBeInTheDocument()
    expect(within(dialog).queryByRole('button', { name: /Create token/ })).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke: Backup script' }))
    expect(await within(dialog).findByText('revoked')).toBeInTheDocument()
  })

  it('works the menu by keyboard', async () => {
    mockApi(routes)
    renderApp('/settings/people')
    const button = await screen.findByRole('button', { name: 'More actions for Tom Example' })
    fireEvent.keyDown(button, { key: 'ArrowDown' })
    const menu = screen.getByRole('menu')
    const items = within(menu).getAllByRole('menuitem')
    await waitFor(() => expect(items[0]).toHaveFocus())
    fireEvent.keyDown(menu, { key: 'End' })
    expect(items[items.length - 1]).toHaveTextContent('Delete')
    expect(items[items.length - 1]).toHaveFocus()
    fireEvent.keyDown(menu, { key: 'Escape' })
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })
})

describe('people & access for tree owners', () => {
  const owner = {
    ...loggedInState,
    user: { ...loggedInState.user!, id: 2, role: 'user' as const },
  }

  it('lists the members with a role select and adds an existing account', async () => {
    let sent: unknown
    mockApi({
      ...routes,
      'GET /api/auth/state': [200, owner],
      'POST /api/trees/1/members': (body) => {
        sent = body
        return [201, members[1]]
      },
    })
    const { container } = renderApp('/settings/people')
    const people = await screen.findByRole('list', { name: 'People' })
    expect(within(people).getAllByRole('listitem')).toHaveLength(2)
    expect(within(people).getByLabelText('Role of Tom Example')).toHaveValue('viewer')
    expect(screen.queryByRole('button', { name: '+ Invite someone' })).not.toBeInTheDocument()
    const menu = await openMenu('Tom Example')
    expect(within(menu).getAllByRole('menuitem').map((i) => i.textContent)).toEqual(['Remove from tree'])
    expect(await axeViolations(container)).toEqual([])
    fireEvent.keyDown(menu, { key: 'Escape' })

    fireEvent.click(screen.getByRole('button', { name: '+ Add an existing account' }))
    const dialog = screen.getByRole('dialog', { name: 'Add an existing account' })
    fireEvent.change(within(dialog).getByLabelText(/^Username/), { target: { value: 'lena' } })
    fireEvent.change(within(dialog).getByLabelText('Role in Weber family'), { target: { value: 'editor' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Add member/ }))
    await waitFor(() => expect(sent).toEqual({ username: 'lena', role: 'editor' }))
  })

  it('shows the tree’s service accounts under Apps & integrations', async () => {
    mockApi({
      ...routes,
      'GET /api/auth/state': [200, owner],
      'GET /api/trees/1/members': [200, [...members, { userId: 3, username: 'diary', displayName: 'Voice diary', kind: 'service', role: 'editor', disabled: false }]],
      'GET /api/immich/settings': [404, { error: 'not found' }],
    })
    renderApp('/settings/apps')
    const services = await screen.findByRole('list', { name: 'Service accounts' })
    expect(within(services).getByLabelText('Role of Voice diary')).toHaveValue('editor')
    expect(screen.queryByRole('button', { name: '+ New service account' })).not.toBeInTheDocument()
  })
})

describe('service accounts', () => {
  it('lists them under Apps & integrations, creates one and opens its tokens', async () => {
    let sent: unknown
    const svc = {
      ...base,
      id: 6,
      username: 'scanner',
      kind: 'service' as const,
      trees: [{ id: 1, name: 'Weber family', role: 'viewer' as const }],
    }
    mockApi({
      ...routes,
      'GET /api/immich/settings': [404, { error: 'not found' }],
      'POST /api/users': (body) => {
        sent = body
        return [201, { user: svc }]
      },
      'GET /api/users/6/tokens': [200, []],
      'POST /api/users/6/tokens': (body) => {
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
    const { container } = renderApp('/settings/apps')
    const services = await screen.findByRole('list', { name: 'Service accounts' })
    expect(within(services).getByText('Voice diary')).toBeInTheDocument()
    expect(within(services).getByLabelText('Role of Voice diary')).toHaveValue('editor')
    expect(within(within(services).getByLabelText('Role of Voice diary')).queryByRole('option', { name: 'Owner' })).toBeNull()
    expect(await axeViolations(container)).toEqual([])
    const menu = await openMenu('Voice diary')
    expect(within(menu).queryByRole('menuitem', { name: 'Reset password' })).not.toBeInTheDocument()
    fireEvent.keyDown(menu, { key: 'Escape' })

    fireEvent.click(screen.getByRole('button', { name: '+ New service account' }))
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
    fireEvent.change(within(dialog).getByLabelText(/^Your password/), { target: { value: 'my-own-password' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /Create token/ }))
    expect(await within(dialog).findByLabelText('API token')).toHaveValue('gotree_svc')
    expect(sent).toEqual({ ...presets.read, name: 'Phone', expiresOn: '', treeId: 1, currentPassword: 'my-own-password' })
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
