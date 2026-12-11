import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'
import { AccountMenu } from './AccountMenu'

function setup() {
  const onLogOut = vi.fn()
  const user = userEvent.setup()
  const result = render(
    <div>
      <AccountMenu name="Anna Weber" onLogOut={onLogOut} />
      <button type="button">Elsewhere</button>
    </div>,
  )
  const button = screen.getByRole('button', { name: 'Anna Weber, account menu' })
  return { ...result, onLogOut, user, button }
}

describe('account menu', () => {
  afterEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
  })

  it('opens on click, says who is signed in and passes axe', async () => {
    const { user, button, container } = setup()
    expect(button).toHaveAttribute('aria-haspopup', 'menu')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()

    await user.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    const menu = screen.getByRole('menu', { name: 'Signed in as Anna Weber' })
    expect(button).toHaveAttribute('aria-controls', menu.id)
    expect(screen.getByRole('menuitemradio', { name: 'System' })).toHaveFocus()
    expect(await axeViolations(container)).toEqual([])
  })

  it('moves through the items with the arrow keys and closes on Escape', async () => {
    const { user, button } = setup()
    button.focus()
    await user.keyboard('{ArrowDown}')
    const system = screen.getByRole('menuitemradio', { name: 'System' })
    const logOut = screen.getByRole('menuitem', { name: 'Log out' })
    expect(system).toHaveFocus()

    await user.keyboard('{ArrowDown}')
    expect(screen.getByRole('menuitemradio', { name: 'Light' })).toHaveFocus()
    await user.keyboard('{End}')
    expect(logOut).toHaveFocus()
    await user.keyboard('{ArrowDown}')
    expect(system).toHaveFocus()
    await user.keyboard('{ArrowUp}')
    expect(logOut).toHaveFocus()
    await user.keyboard('{Home}')
    expect(system).toHaveFocus()
    await user.keyboard('d')
    expect(screen.getByRole('menuitemradio', { name: 'Dark' })).toHaveFocus()

    await user.keyboard('{Escape}')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button).toHaveFocus()

    await user.keyboard('{ArrowUp}')
    expect(logOut).not.toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: 'Log out' })).toHaveFocus()
  })

  it('closes on a click outside', async () => {
    const { user, button } = setup()
    await user.click(button)
    expect(screen.getByRole('menu')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Elsewhere' }))
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button).toHaveAttribute('aria-expanded', 'false')
  })

  it('changes and remembers the theme', async () => {
    const { user, button } = setup()
    await user.click(button)
    expect(screen.getByRole('menuitemradio', { name: 'System' })).toHaveAttribute('aria-checked', 'true')

    await user.click(screen.getByRole('menuitemradio', { name: 'Dark' }))
    expect(document.documentElement).toHaveClass('dark')
    expect(localStorage.getItem('gotree-theme')).toBe('dark')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(button).toHaveFocus()

    await user.keyboard('{Enter}')
    expect(screen.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true')
    expect(screen.getByRole('menuitemradio', { name: 'System' })).toHaveAttribute('aria-checked', 'false')
    await user.keyboard('{Home}{Enter}')
    expect(document.documentElement).not.toHaveClass('dark')
    expect(localStorage.getItem('gotree-theme')).toBeNull()
  })

  it('logs out', async () => {
    const { user, button, onLogOut } = setup()
    await user.click(button)
    await user.click(screen.getByRole('menuitem', { name: 'Log out' }))
    expect(onLogOut).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('logs out of the app from the header', async () => {
    const fetchMock = mockApi({ 'POST /api/auth/logout': [204] })
    const user = userEvent.setup()
    renderApp('/')
    await user.click(await screen.findByRole('button', { name: 'admin, account menu' }))
    await user.click(screen.getByRole('menuitem', { name: 'Log out' }))
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/api/auth/logout'), expect.anything()),
    )
  })
})
