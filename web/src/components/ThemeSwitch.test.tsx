import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { ThemeSwitch } from './ThemeSwitch'

describe('theme switch', () => {
  afterEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
  })

  it('switches to dark and back to the system theme', () => {
    render(<ThemeSwitch />)
    const select = screen.getByLabelText('Theme')
    expect(select).toHaveValue('system')

    fireEvent.change(select, { target: { value: 'dark' } })
    expect(document.documentElement).toHaveClass('dark')
    expect(localStorage.getItem('gotree-theme')).toBe('dark')

    fireEvent.change(select, { target: { value: 'system' } })
    expect(document.documentElement).not.toHaveClass('dark')
    expect(localStorage.getItem('gotree-theme')).toBeNull()
  })
})
