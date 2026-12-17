import { useInfiniteQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { listPersons } from '../api/endpoints'
import { Button } from '../components/Button'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { useDebounced } from '../hooks/useDebounced'
import { useShortcuts } from '../hooks/useShortcuts'
import { fullName, lifespan } from '../lib/people'
import { Avatar } from '../media/Avatar'
import { PersonDialog } from '../people/PersonDialog'

const pageSize = 50

export function PeoplePage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const [query, setQuery] = useState(params.get('q') ?? '')
  const q = useDebounced(query.trim())
  const creating = params.get('new') === '1'

  // In the address, so Back from a person returns to the same results.
  const inAddress = params.get('q') ?? ''
  useEffect(() => {
    if (q === inAddress) return
    setParams(
      (p) => {
        if (q) p.set('q', q)
        else p.delete('q')
        return p
      },
      { replace: true },
    )
  }, [q, inAddress, setParams])

  const people = useInfiniteQuery({
    queryKey: ['persons', 'list', q],
    queryFn: ({ pageParam, signal }) => listPersons(q, pageSize, pageParam, signal),
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.items.length, 0)
      return loaded < last.total ? loaded : undefined
    },
  })
  const items = people.data?.pages.flatMap((p) => p.items) ?? []
  const total = people.data?.pages[0]?.total ?? 0

  const setCreating = (on: boolean) =>
    setParams(
      (p) => {
        if (on) p.set('new', '1')
        else p.delete('new')
        return p
      },
      { replace: true },
    )

  useShortcuts({
    '/': () => document.getElementById('people-search')?.focus(),
    n: () => setCreating(true),
  })

  let status = t('common.searching')
  if (!people.isPending) status = q ? t('people.found', { count: total }) : t('people.count', { count: total })

  return (
    <Page width="list" className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <PageHeading title={t('nav.people')}>{t('nav.people')}</PageHeading>
        <Button onClick={() => setCreating(true)}>
          + {t('person.new')}
          <span className="sr-only"> ({t('shortcuts.key', { key: 'n' })})</span>
        </Button>
      </div>

      <search className="block max-w-3xl">
        <label htmlFor="people-search" className="block text-sm font-medium">
          {t('people.search')}
        </label>
        <input
          id="people-search"
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-describedby="people-status"
          placeholder={t('people.searchPlaceholder')}
          className="mt-1 block min-h-control w-full rounded-lg border border-slate-500 bg-white px-3 text-base dark:border-slate-500 dark:bg-slate-900"
        />
      </search>
      <p id="people-status" role="status" className="text-sm text-slate-600 dark:text-slate-400">
        {people.isError ? t('common.loadFailed') : status}
      </p>

      {items.length > 0 && (
        <ul className="gt-list-columns divide-y divide-slate-200 rounded-xl bg-surface shadow-sm border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
          {items.map((p) => (
            <li key={p.id}>
              <Link
                to={`/people/${p.id}`}
                className="flex min-h-14 items-center justify-between gap-3 px-4 py-2 hover:bg-slate-50 dark:hover:bg-slate-900"
              >
                <span className="flex items-center gap-3">
                  <Avatar person={p} size={40} />
                  <span className="font-medium">{fullName(p) ?? t('person.unknown')}</span>
                </span>
                <span className="shrink-0 text-sm text-slate-600 dark:text-slate-400">{lifespan(p)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {!people.isPending && total === 0 && !q && (
        <div className="rounded-xl border border-dashed border-slate-300 p-6 text-center dark:border-slate-700">
          <p>{t('people.empty')}</p>
        </div>
      )}
      {people.hasNextPage && (
        <Button variant="secondary" onClick={() => void people.fetchNextPage()} busy={people.isFetchingNextPage}>
          {t('people.more')}
        </Button>
      )}

      <PersonDialog open={creating} onClose={() => setCreating(false)} onSaved={(p) => navigate(`/people/${p.id}`)} />
    </Page>
  )
}
