import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { axeViolations } from '../test/axe'
import { mockApi, renderApp } from '../test/render'

const sheetPages = [
  'Photos & media',
  'Stories',
  'Heirlooms',
  'Migration map',
  'Statistics',
  'Transcribe',
  'Research',
  'Relationships',
  'Data quality',
  'Sharing',
  'Import & export',
  'Settings',
]

async function setup(path = '/') {
  mockApi({})
  const user = userEvent.setup()
  const result = renderApp(path)
  const nav = await screen.findByRole('navigation', {
    name: 'Main navigation',
  })
  const more = within(nav).getByRole('button', { name: 'More' })
  return { ...result, user, more }
}

describe('the phone navigation sheet', () => {
  it('opens from the More tab and lists every page the bar has no room for', async () => {
    const { user, more, container } = await setup()
    expect(more).toHaveAttribute('aria-haspopup', 'dialog')
    expect(more).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    await user.click(more)
    const sheet = screen.getByRole('dialog', { name: 'More pages' })
    expect(more).toHaveAttribute('aria-expanded', 'true')
    expect(
      within(sheet)
        .getAllByRole('link')
        .map((l) => l.textContent),
    ).toEqual(sheetPages)
    expect(within(sheet).getByRole('link', { name: 'Import & export' })).toHaveAttribute('href', '/import-export')
    expect(await axeViolations(container)).toEqual([])
  })

  it('closes on Escape and gives focus back to the More tab', async () => {
    const { user, more } = await setup()
    await user.click(more)
    // Browsers move focus into a modal dialog; jsdom's stand-in does not.
    within(screen.getByRole('dialog')).getByRole('button', { name: 'Close' }).focus()

    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(more).toHaveFocus()
    expect(more).toHaveAttribute('aria-expanded', 'false')
  })

  it('closes from its close button and from a tap on the backdrop', async () => {
    const { user, more } = await setup()
    await user.click(more)
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(more).toHaveFocus()

    await user.click(more)
    await user.click(screen.getByRole('dialog'))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('closes on navigation and marks More as current on its pages', async () => {
    const { user, more } = await setup()
    expect(more).not.toHaveAttribute('aria-current')

    await user.click(more)
    await user.click(within(screen.getByRole('dialog')).getByRole('link', { name: 'Stories' }))

    const heading = await screen.findByRole('heading', {
      level: 1,
      name: 'Stories',
    })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await waitFor(() => expect(heading).toHaveFocus())
    expect(more).toHaveAttribute('aria-current', 'true')
  })

  it('marks the current page inside the sheet', async () => {
    const { user, more } = await setup('/settings/account')
    expect(more).toHaveAttribute('aria-current', 'true')
    await user.click(more)
    expect(
      within(screen.getByRole('dialog')).getByRole('link', {
        name: 'Settings',
      }),
    ).toHaveAttribute('aria-current', 'page')
  })
})
