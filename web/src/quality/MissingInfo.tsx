import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { getAuthState } from '../api/client'
import { createTask, getMissing } from '../api/endpoints'
import type { Gap, GapKind, PersonRef } from '../api/types'
import { Button } from '../components/Button'
import { fullName, lifespan } from '../lib/people'

const kinds: GapKind[] = ['sex', 'birth_date', 'birthplace', 'parents', 'death', 'birth_source', 'photo']

// Thousands of rows at once make the page slow on phones.
const pageSize = 100

/** People across the tree with what is missing for them, filterable by kind. */
export function MissingInfo() {
  const { t } = useTranslation()
  const listId = useId()
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  // Kept in state as well as in the address: a navigation updates the
  // address only after a transition, and the radio must follow the click.
  const [kind, setKind] = useState(() => kinds.find((k) => k === params.get('kind')) ?? null)
  const [limit, setLimit] = useState(pageSize)
  const listRef = useRef<HTMLUListElement>(null)
  // The first row that "Show more" adds takes the focus, as the button may
  // be gone once everything shows.
  const focusRow = useRef<number | null>(null)
  const radioName = useId()
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const canEdit = auth.data?.tree?.role === 'owner' || auth.data?.tree?.role === 'editor'
  const missing = useQuery({ queryKey: ['missing'], queryFn: ({ signal }) => getMissing(signal) })

  const name = (p: PersonRef | undefined) => (p && fullName(p)) ?? t('person.unknown')
  const taskTitle = (gap: Gap, p: PersonRef | undefined) =>
    t(`research.suggestion_${gap.origin?.split(':')[1] as 'missing_birth'}`, { name: name(p) })
  const makeTask = useMutation({
    mutationFn: ({ gap, personId }: { gap: Gap; personId: number }) =>
      createTask({
        title: taskTitle(gap, missing.data?.persons[personId]),
        status: 'open',
        priority: 'normal',
        dueOn: '',
        notes: '',
        origin: gap.origin ?? '',
        links: [{ entityType: 'person', entityId: personId }],
      }),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ['missing'] })
      void queryClient.invalidateQueries({ queryKey: ['person'] })
      void queryClient.invalidateQueries({ queryKey: ['research'] })
    },
  })

  useEffect(() => {
    if (focusRow.current === null) return
    listRef.current?.querySelectorAll<HTMLAnchorElement>(':scope > li > div > a')[focusRow.current]?.focus()
    focusRow.current = null
  }, [limit])

  const choose = (k: GapKind | null) => {
    setLimit(pageSize)
    setKind(k)
    setParams(k ? { kind: k } : {}, { replace: true })
  }

  const report = missing.data
  const items = report ? (kind ? report.items.filter((it) => it.gaps.some((g) => g.kind === kind)) : report.items) : []
  const shown = items.slice(0, limit)
  const status = missing.isPending
    ? t('app.loading')
    : missing.isError
      ? t('common.loadFailed')
      : report?.items.length === 0
        ? t('quality.missingNone')
        : items.length === 0
          ? t('quality.missingNoneOfKind')
          : t('quality.missingCount', { count: items.length })

  return (
    <div className="space-y-6">
      <p className="text-slate-700 dark:text-slate-300">{t('quality.missingIntro')}</p>
      {report && report.items.length > 0 && (
        <fieldset>
          <legend className="text-sm font-medium">{t('quality.filterLabel')}</legend>
          <div className="mt-2 flex flex-wrap gap-2">
            {[null, ...kinds].map((k) => (
              <label
                key={k ?? 'all'}
                className="inline-flex min-h-control cursor-pointer items-center gap-2 rounded-full border border-slate-500 px-3 text-slate-800 hover:bg-slate-100 has-checked:border-brand-700 has-checked:bg-brand-50 has-checked:font-semibold dark:text-slate-100 dark:hover:bg-slate-800 dark:has-checked:border-brand-100 dark:has-checked:bg-slate-800"
              >
                <input
                  type="radio"
                  name={radioName}
                  checked={kind === k}
                  onChange={() => choose(k)}
                  aria-controls={listId}
                  className="size-4 accent-brand-700"
                />
                <span>{k ? t(`quality.gap.${k}`) : t('quality.gapAll')}</span>{' '}
                <span className="tabular-nums text-slate-600 dark:text-slate-400">
                  {k ? report.counts[k] : report.items.length}
                </span>
              </label>
            ))}
          </div>
        </fieldset>
      )}

      <p role="status" className="text-sm text-slate-600 dark:text-slate-400">
        {status}
      </p>
      {canEdit && !kind && items.length > 0 && (
        <p className="text-sm text-slate-600 dark:text-slate-400">{t('quality.missingPickKind')}</p>
      )}

      {makeTask.isError && (
        <p role="alert" className="font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: makeTask.error.message })}
        </p>
      )}
      {report && shown.length > 0 && (
        <ul
          ref={listRef}
          id={listId}
          aria-label={kind ? t(`quality.gap.${kind}`) : t('quality.gapAll')}
          className="divide-y divide-slate-200 rounded-xl border border-slate-200 bg-surface shadow-sm dark:divide-slate-800 dark:border-slate-800"
        >
          {shown.map((it) => {
            const p = report.persons[it.personId]
            const span = p ? lifespan(p) : ''
            const gap = kind ? it.gaps.find((g) => g.kind === kind) : undefined
            const taskId = gap?.origin ? report.taskIds[gap.origin] : undefined
            return (
              <li key={it.personId} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2">
                <div className="min-w-0 flex-1 basis-48">
                  <Link
                    to={`/people/${it.personId}`}
                    className="inline-flex min-h-control items-center font-medium text-brand-700 underline dark:text-brand-100"
                  >
                    {name(p)}
                  </Link>
                  {span && <span className="ms-2 text-sm text-slate-600 dark:text-slate-400">{span}</span>}
                  {!kind && (
                    <p className="text-sm text-slate-700 dark:text-slate-300">
                      {it.gaps.map((g) => t(`quality.gap.${g.kind}`)).join(' · ')}
                    </p>
                  )}
                </div>
                {gap?.origin &&
                  (taskId ? (
                    <Link
                      to="/research"
                      className="inline-flex min-h-control shrink-0 items-center text-sm text-slate-600 underline dark:text-slate-400"
                    >
                      {t('research.taskExists')}
                      <span className="sr-only">: {taskTitle(gap, p)}</span>
                    </Link>
                  ) : (
                    canEdit && (
                      <Button
                        variant="ghost"
                        className="shrink-0"
                        busy={makeTask.isPending && makeTask.variables?.gap.origin === gap.origin}
                        onClick={() => makeTask.mutate({ gap, personId: it.personId })}
                      >
                        {t('research.makeTask')}
                        <span className="sr-only">: {taskTitle(gap, p)}</span>
                      </Button>
                    )
                  ))}
              </li>
            )
          })}
        </ul>
      )}
      {items.length > shown.length && (
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="secondary" onClick={() => {
              focusRow.current = shown.length
              setLimit((n) => n + pageSize)
            }}>
            {t('quality.showMore', { count: Math.min(pageSize, items.length - shown.length) })}
          </Button>
          <span className="text-sm text-slate-600 dark:text-slate-400">
            {t('quality.shownOf', { shown: shown.length, total: items.length })}
          </span>
        </div>
      )}
    </div>
  )
}
