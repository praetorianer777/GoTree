import { QueryClientProvider } from '@tanstack/react-query'
import { screen, render, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import type { Place, PlaceRef } from '../api/types'
import { createQueryClient } from '../lib/queryClient'
import { PlaceField } from './PlaceField'

const place = (id: number, name: string, parentId: number | null, fullName: string): Place =>
  ({ id, name, parentId, fullName, placeType: '', lat: null, lng: null, notes: '' }) as Place

function Field() {
  const [value, setValue] = useState<PlaceRef | null>(null)
  return <PlaceField value={value} onChange={setValue} />
}

describe('PlaceField', () => {
  it('reuses an existing parent whatever case it is typed in (#157)', async () => {
    const germany = place(1, 'Germany', null, 'Germany')
    const berlin = place(2, 'Berlin', 1, 'Berlin, Germany')
    const created: { name: string; parentId: number | null }[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(String(input), 'http://localhost')
        let body: unknown = []
        if (init?.method === 'POST') {
          const p = JSON.parse(String(init.body)) as { name: string; parentId: number | null }
          created.push(p)
          body = place(200 + created.length, p.name, p.parentId, `${p.name}, …`)
        } else {
          const q = (url.searchParams.get('q') ?? '').toLowerCase()
          body = q === 'germany' ? [germany, berlin] : []
        }
        return Promise.resolve(
          new Response(JSON.stringify(body), { status: init?.method === 'POST' ? 201 : 200, headers: { 'Content-Type': 'application/json' } }),
        )
      }),
    )
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={createQueryClient({ retry: false })}>
        <Field />
      </QueryClientProvider>,
    )
    await user.type(screen.getByRole('searchbox', { name: 'Place' }), 'Brandenburg, germany')
    await user.click(await screen.findByRole('button', { name: /Create .*Brandenburg, germany/ }))
    await waitFor(() => expect(created).toHaveLength(1))
    expect(created[0]).toMatchObject({ name: 'Brandenburg', parentId: 1 })
  })
})
