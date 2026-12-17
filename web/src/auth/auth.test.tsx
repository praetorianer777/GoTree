import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { axeViolations } from '../test/axe'
import { loggedInState, mockApi, renderApp } from '../test/render'

const loggedOut = { setupRequired: false, user: null, tree: null }

describe('first-run setup', () => {
  it('creates the admin and lands in the app', async () => {
    const fetchMock = mockApi({
      'GET /api/auth/state': [200, { setupRequired: true, user: null, tree: null }],
      'POST /api/auth/setup': [200, loggedInState],
    })
    const user = userEvent.setup()
    const { container } = renderApp()

    expect(await screen.findByRole('heading', { level: 1, name: 'Set up GoTree' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.type(screen.getByLabelText('Name of your family tree'), 'Weber family')
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Repeat password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account and start' }))

    expect(await screen.findByRole('navigation', { name: 'Main navigation' })).toBeInTheDocument()
    const setupCall = fetchMock.mock.calls.find(([, init]) => init?.method === 'POST')
    expect(JSON.parse(String(setupCall?.[1]?.body))).toEqual({
      username: 'admin',
      password: 'correct horse battery',
      treeName: 'Weber family',
    })
  })

  it('checks that the passwords match before sending anything', async () => {
    const fetchMock = mockApi({ 'GET /api/auth/state': [200, { setupRequired: true, user: null, tree: null }] })
    const user = userEvent.setup()
    renderApp()
    await screen.findByRole('heading', { name: 'Set up GoTree' })

    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Repeat password'), 'something else')
    await user.click(screen.getByRole('button', { name: 'Create account and start' }))

    const confirm = screen.getByLabelText('Repeat password')
    expect(confirm).toHaveAttribute('aria-invalid', 'true')
    expect(confirm).toHaveAccessibleDescription('The passwords do not match.')
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false)
  })

  it('shows server-side field errors next to the field', async () => {
    mockApi({
      'GET /api/auth/state': [200, { setupRequired: true, user: null, tree: null }],
      'POST /api/auth/setup': [422, { error: 'invalid input', fields: { password: 'must be at least 10 characters' } }],
    })
    const user = userEvent.setup()
    renderApp()
    await screen.findByRole('heading', { name: 'Set up GoTree' })
    await user.type(screen.getByLabelText(/^Password/), 'short')
    await user.type(screen.getByLabelText('Repeat password'), 'short')
    await user.click(screen.getByRole('button', { name: 'Create account and start' }))

    await waitFor(() => expect(screen.getByLabelText(/^Password/)).toHaveAttribute('aria-invalid', 'true'))
    expect(screen.getByLabelText(/^Password/)).toHaveAccessibleDescription(
      expect.stringContaining('must be at least 10 characters'),
    )
  })

  it('asks for the setup code from the server log when the server wants it', async () => {
    let sent: unknown
    mockApi({
      'GET /api/auth/state': [200, { setupRequired: true, setupCodeRequired: true, user: null, tree: null }],
      'POST /api/auth/setup': (body) => {
        sent = body
        return [403, { error: 'the setup code is missing or wrong', fields: { setupCode: 'is missing or wrong' }, code: 'setup_code' }]
      },
    })
    const user = userEvent.setup()
    const { container } = renderApp()
    await screen.findByRole('heading', { name: 'Set up GoTree' })
    expect(await axeViolations(container)).toEqual([])

    await user.type(screen.getByLabelText(/^Setup code/), 'abcd-efgh')
    await user.type(screen.getByLabelText(/^Password/), 'correct horse battery')
    await user.type(screen.getByLabelText('Repeat password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Create account and start' }))

    await waitFor(() => expect(screen.getByLabelText(/^Setup code/)).toHaveAttribute('aria-invalid', 'true'))
    expect(screen.getByLabelText(/^Setup code/)).toHaveAccessibleDescription(
      expect.stringContaining('This is not the setup code from the server log.'),
    )
    expect(sent).toMatchObject({ setupCode: 'abcd-efgh' })
  })

  it('does not ask for a setup code on the server\'s own machine', async () => {
    mockApi({ 'GET /api/auth/state': [200, { setupRequired: true, setupCodeRequired: false, user: null, tree: null }] })
    renderApp()
    await screen.findByRole('heading', { name: 'Set up GoTree' })
    expect(screen.queryByLabelText(/^Setup code/)).toBeNull()
  })
})

describe('login', () => {
  it('logs in and out', async () => {
    let state: unknown = loggedOut
    mockApi({
      'GET /api/auth/state': () => [200, state],
      'POST /api/auth/login': (body) => {
        const { password } = body as { password: string }
        if (password !== 'correct horse battery') return [401, { error: 'wrong username or password' }]
        state = loggedInState
        return [204]
      },
      'POST /api/auth/logout': () => {
        state = loggedOut
        return [204]
      },
    })
    const user = userEvent.setup()
    const { container } = renderApp()

    expect(await screen.findByRole('heading', { level: 1, name: 'Sign in' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Renée French' })).toHaveAttribute('href', 'https://reneefrench.blogspot.com/')
    expect(screen.getByRole('link', { name: 'CC BY 4.0' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    await user.type(screen.getByLabelText('Username'), 'admin')
    await user.type(screen.getByLabelText('Password'), 'wrong')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Wrong username or password.')

    await user.clear(screen.getByLabelText('Password'))
    await user.type(screen.getByLabelText('Password'), 'correct horse battery')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByText('Weber family')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'admin, account menu' }))
    await user.click(screen.getByRole('menuitem', { name: 'Log out' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Sign in' })).toBeInTheDocument()
  })

  it('explains throttling', async () => {
    mockApi({
      'GET /api/auth/state': [200, loggedOut],
      'POST /api/auth/login': [429, { error: 'too many failed logins' }],
    })
    const user = userEvent.setup()
    renderApp()
    await screen.findByRole('heading', { name: 'Sign in' })
    await user.type(screen.getByLabelText('Username'), 'admin')
    await user.type(screen.getByLabelText('Password'), 'whatever')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('wait 15 minutes')
  })
})

describe('temporary passwords', () => {
  it('switches to the password page when the server insists on a new password', async () => {
    let state = loggedInState
    mockApi({
      'GET /api/auth/state': () => [200, state],
      'GET /api/persons': () => {
        state = { ...loggedInState, passwordChangeRequired: true }
        return [403, { error: 'choose a new password first', code: 'password_change_required' }]
      },
    })
    renderApp('/people')
    expect(await screen.findByRole('heading', { name: 'Choose your own password' })).toBeInTheDocument()
  })

  it('explains an expired temporary password', async () => {
    mockApi({
      'GET /api/auth/state': [200, loggedOut],
      'POST /api/auth/login': [
        401,
        { error: 'this temporary password has expired; ask an administrator for a new one', code: 'password_expired' },
      ],
    })
    const user = userEvent.setup()
    renderApp()
    await screen.findByRole('heading', { name: 'Sign in' })
    await user.type(screen.getByLabelText('Username'), 'ada')
    await user.type(screen.getByLabelText('Password'), 'temporary-12')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('ask an administrator for a new one')
  })
})
