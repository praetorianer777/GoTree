import { act, fireEvent, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import i18n, { browserLanguage, resolveLanguage, storedLanguageChoice } from '../i18n'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'

afterEach(async () => {
  localStorage.clear()
  await act(() => i18n.changeLanguage('en'))
})

describe('language', () => {
  it('follows the browser: German for de*, otherwise English', () => {
    vi.stubGlobal('navigator', { ...navigator, languages: ['de-AT', 'en'] })
    expect(browserLanguage()).toBe('de')
    vi.stubGlobal('navigator', { ...navigator, languages: ['fr-FR', 'en-GB'] })
    expect(browserLanguage()).toBe('en')
    vi.stubGlobal('navigator', { ...navigator, languages: ['fr-FR'] })
    expect(browserLanguage()).toBe('en')
    expect(resolveLanguage('de')).toBe('de')
  })

  it('switches in Settings, remembers the choice and sets <html lang>', async () => {
    mockApi({ 'GET /api/tokens': [200, []] })
    const { container } = renderApp('/settings/appearance')
    const german = await screen.findByRole('radio', { name: 'Deutsch' })
    expect(screen.getByRole('radio', { name: 'Browser language' })).toBeChecked()

    fireEvent.click(german)
    expect(await screen.findByRole('heading', { level: 1, name: 'Einstellungen' })).toBeInTheDocument()
    expect(screen.getByRole('group', { name: 'Sprache' })).toBeInTheDocument()
    expect(storedLanguageChoice()).toBe('de')
    expect(localStorage.getItem('gotree-language')).toBe('de')
    expect(document.documentElement.lang).toBe('de')
    expect(await axeViolations(container)).toEqual([])

    fireEvent.click(screen.getByRole('radio', { name: 'Browsersprache' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Settings' })).toBeInTheDocument()
    expect(localStorage.getItem('gotree-language')).toBeNull()
    expect(document.documentElement.lang).toBe('en')
  })

  it('offers a switch on the sign-in page', async () => {
    mockApi({ 'GET /api/auth/state': [200, { setupRequired: false, user: null, tree: null }] })
    renderApp('/')
    fireEvent.click(await screen.findByRole('button', { name: 'Deutsch' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Anmelden' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Deutsch' })).toHaveAttribute('aria-pressed', 'true')
    expect(localStorage.getItem('gotree-language')).toBe('de')
  })
})
