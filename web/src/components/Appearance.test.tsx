import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { AccountMenu } from './AccountMenu'
import { ModeSwitch, PaletteSwitch } from './Appearance'

describe('appearance', () => {
  afterEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
    delete document.documentElement.dataset.theme
  })

  it('switches the theme and remembers it', async () => {
    const user = userEvent.setup()
    render(<PaletteSwitch />)
    expect(screen.getByRole('radio', { name: /Forest/ })).toBeChecked()

    await user.click(screen.getByRole('radio', { name: /Paper & ink/ }))
    expect(document.documentElement.dataset.theme).toBe('paper')
    expect(localStorage.getItem('gotree-palette')).toBe('paper')

    await user.click(screen.getByRole('radio', { name: /Forest/ }))
    expect(document.documentElement.dataset.theme).toBe('forest')
    expect(localStorage.getItem('gotree-palette')).toBeNull()
  })

  it('keeps the mode in step with the account menu', async () => {
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <ModeSwitch />
        <AccountMenu name="admin" onLogOut={() => {}} />
      </MemoryRouter>,
    )
    expect(screen.getByRole('radio', { name: 'System' })).toBeChecked()

    await user.click(screen.getByRole('radio', { name: 'Dark' }))
    expect(document.documentElement).toHaveClass('dark')
    expect(localStorage.getItem('gotree-theme')).toBe('dark')

    await user.click(screen.getByRole('button', { name: 'admin, account menu' }))
    expect(screen.getByRole('menuitemradio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true')
    await user.click(screen.getByRole('menuitemradio', { name: 'Light' }))
    expect(screen.getByRole('radio', { name: 'Light' })).toBeChecked()
    expect(document.documentElement).not.toHaveClass('dark')
  })
})
