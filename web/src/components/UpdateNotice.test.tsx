import { act, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { MemoryRouter, Link } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { RegisterSWOptions } from 'vite-plugin-pwa/types'
import { axeViolations } from '../test/axe'

const pwa = vi.hoisted(() => ({
  options: undefined as RegisterSWOptions | undefined,
  updateSW: vi.fn<(reload?: boolean) => Promise<void>>(() => Promise.resolve()),
}))

vi.mock('virtual:pwa-register', () => ({
  registerSW: (options: RegisterSWOptions) => {
    pwa.options = options
    return pwa.updateSW
  },
}))

// The update state lives in a module, so each test starts from a fresh copy.
async function setup({ registered = true } = {}) {
  vi.resetModules()
  pwa.updateSW.mockClear()
  const sw = await import('../lib/swUpdate')
  const { UpdateNotice } = await import('./UpdateNotice')
  sw.startServiceWorker()
  const skip = vi.fn()
  const reg = { installing: null, waiting: { postMessage: skip }, update: vi.fn(() => Promise.resolve()) }
  if (registered) pwa.options!.onRegisteredSW!('/sw.js', reg as unknown as ServiceWorkerRegistration)
  const view = render(
    <MemoryRouter initialEntries={['/']}>
      <Link to="/people">People</Link>
      <label>
        Notes <textarea />
      </label>
      <search>
        <input type="search" aria-label="Find" />
      </search>
      <UpdateNotice />
    </MemoryRouter>,
  )
  const announce = () => act(() => pwa.options!.onNeedRefresh!())
  return { ...view, reg, skip, announce }
}

describe('update notice', () => {
  beforeEach(() => {
    vi.useRealTimers()
    Object.defineProperty(navigator, 'serviceWorker', { value: new EventTarget(), configurable: true })
  })
  afterEach(() => {
    Reflect.deleteProperty(navigator, 'serviceWorker')
  })

  it('stays hidden until a new version waits, then offers a reload in a live region', async () => {
    const { container, announce, skip } = await setup()
    const status = screen.getByRole('status')
    expect(status).toBeEmptyDOMElement()
    announce()
    expect(screen.getByRole('region', { name: /A new version of GoTree is ready/ })).toBeInTheDocument()
    expect(status).toHaveTextContent('GoTree does not reload on its own')
    expect(await axeViolations(container)).toEqual([])
    expect(skip).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Reload now' }))
    expect(skip).toHaveBeenCalledWith({ type: 'SKIP_WAITING' })
  })

  it('shrinks to a button on "Later" and comes back from it', async () => {
    const { announce, skip } = await setup()
    announce()
    fireEvent.click(screen.getByRole('button', { name: 'Later' }))
    expect(screen.queryByRole('region')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Update available/ }))
    expect(screen.getByRole('button', { name: 'Reload now' })).toBeInTheDocument()
    expect(skip).not.toHaveBeenCalled()
  })

  it('asks before reloading over typed input, but not over a search', async () => {
    const { announce, skip } = await setup()
    announce()
    fireEvent.input(screen.getByRole('searchbox', { name: 'Find' }), { target: { value: 'Anna' } })
    fireEvent.input(screen.getByRole('textbox', { name: 'Notes' }), { target: { value: 'Half a sentence' } })
    fireEvent.click(screen.getByRole('button', { name: 'Reload now' }))
    expect(skip).not.toHaveBeenCalled()
    expect(screen.getByRole('status')).toHaveTextContent('input that is not saved yet')
    fireEvent.click(screen.getByRole('button', { name: 'Reload anyway' }))
    expect(skip).toHaveBeenCalledWith({ type: 'SKIP_WAITING' })
  })

  it('reloads without asking when only a search was typed', async () => {
    const { announce, skip } = await setup()
    announce()
    fireEvent.input(screen.getByRole('searchbox', { name: 'Find' }), { target: { value: 'Anna' } })
    fireEvent.click(screen.getByRole('button', { name: 'Reload now' }))
    expect(skip).toHaveBeenCalledWith({ type: 'SKIP_WAITING' })
  })

  it('forgets typed input on navigation', async () => {
    const { announce, skip } = await setup()
    announce()
    fireEvent.input(screen.getByRole('textbox', { name: 'Notes' }), { target: { value: 'Half a sentence' } })
    fireEvent.click(screen.getByRole('link', { name: 'People' }))
    fireEvent.click(screen.getByRole('button', { name: 'Reload now' }))
    expect(skip).toHaveBeenCalledWith({ type: 'SKIP_WAITING' })
  })

  it('keeps the first character typed while the form has a render pending (#172)', async () => {
    vi.resetModules()
    const { UpdateNotice } = await import('./UpdateNotice')
    let setSource: (s: string) => void = () => {}
    function Form() {
      const [page, setPage] = useState('')
      const [source, set] = useState('')
      setSource = set
      return (
        <>
          <p>{source}</p>
          <label>
            Page <input value={page} onChange={(e) => setPage(e.target.value)} />
          </label>
        </>
      )
    }
    render(
      <MemoryRouter>
        <Form />
        <UpdateNotice />
      </MemoryRouter>,
    )
    const field = screen.getByRole('textbox', { name: 'Page' })
    const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
    const actEnvironment = g.IS_REACT_ACT_ENVIRONMENT
    g.IS_REACT_ACT_ENVIRONMENT = false
    try {
      // A response arriving outside any event, like a created source: its
      // render is scheduled but has not run yet when the user types.
      setSource('Census 1900')
      // What a browser does on typing, which fireEvent cannot: the value
      // changes, the document's capture listeners run, then the microtasks,
      // and only then React's listener on its root.
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(field, 'p. 4')
      document.dispatchEvent(new Event('input'))
      await Promise.resolve()
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await new Promise((r) => setTimeout(r, 10))
    } finally {
      g.IS_REACT_ACT_ENVIRONMENT = actEnvironment
    }
    expect(screen.getByText('Census 1900')).toBeInTheDocument()
    expect(field).toHaveValue('p. 4')
  })

  it('leaves activation to the plugin when the registration is unknown', async () => {
    const { announce } = await setup({ registered: false })
    announce()
    fireEvent.click(screen.getByRole('button', { name: 'Reload now' }))
    expect(pwa.updateSW).toHaveBeenCalledWith(true)
  })

  it('looks for a new build on navigation, on return to the tab and every hour', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'Date'] })
    const { reg } = await setup()
    // The first check runs on mount.
    expect(reg.update).toHaveBeenCalledTimes(1)
    vi.setSystemTime(Date.now() + 2 * 60_000)
    fireEvent.click(screen.getByRole('link', { name: 'People' }))
    expect(reg.update).toHaveBeenCalledTimes(2)
    // Not again within a minute.
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(reg.update).toHaveBeenCalledTimes(2)
    vi.setSystemTime(Date.now() + 2 * 60_000)
    document.dispatchEvent(new Event('visibilitychange'))
    expect(reg.update).toHaveBeenCalledTimes(3)
    vi.advanceTimersByTime(60 * 60_000)
    expect(reg.update).toHaveBeenCalledTimes(4)
  })
})
