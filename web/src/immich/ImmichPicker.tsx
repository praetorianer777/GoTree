import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { immichFaceUrl, linkImmich, listImmichCandidates } from '../api/endpoints'
import type { ImmichCandidate } from '../api/types'
import { Button } from '../components/Button'
import { Dialog } from '../components/Dialog'
import { TextField } from '../components/TextField'
import { useDebounced } from '../hooks/useDebounced'
import { formatDay } from '../lib/format'
import { fullName } from '../lib/people'
import { immichError } from './errors'

const pageSize = 48
/** Candidates scoring this or more are offered as likely matches. */
const suggestMin = 0.6

interface Props {
  personId: number
  name: string
  currentId: string | null
  onClose: () => void
  onLinked: () => void
}

/** Chooses the person in Immich this person is, by face, with likely matches first. */
export function ImmichPicker({ personId, name, currentId, onClose, onLinked }: Props) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const [limit, setLimit] = useState(pageSize)
  const query = useDebounced(q.trim(), 250)
  const list = useQuery({
    queryKey: ['immich-candidates', personId, query, limit],
    queryFn: ({ signal }) => listImmichCandidates(personId, query, limit, signal),
    placeholderData: (prev) => prev,
  })
  const link = useMutation({ mutationFn: (immichId: string) => linkImmich(personId, immichId), onSuccess: onLinked })
  const candidates = list.data?.candidates ?? []
  const suggested = query ? [] : candidates.filter((c) => c.score >= suggestMin && !c.linkedTo)
  const rest = candidates.filter((c) => !suggested.includes(c))

  return (
    <Dialog open onClose={onClose} title={t('immich.picker.title', { name })} wide>
      <div className="space-y-4">
        <TextField
          label={t('immich.picker.search')}
          type="search"
          value={q}
          onChange={(e) => {
            setQ(e.target.value)
            setLimit(pageSize)
          }}
        />
        {link.isError && (
          <p role="alert" className="font-medium text-red-700 dark:text-red-400">
            {immichError(t, link.error)}
          </p>
        )}
        <p role="status" className="text-sm text-slate-600 dark:text-slate-400">
          {list.isPending ? t('app.loading') : list.isError ? '' : t('immich.picker.count', { count: list.data.total })}
        </p>
        {list.isError && (
          <p role="alert" className="font-medium text-red-700 dark:text-red-400">
            {immichError(t, list.error)}
          </p>
        )}
        {suggested.length > 0 && (
          <CandidateList
            title={t('immich.picker.suggested')}
            candidates={suggested}
            currentId={currentId}
            busy={link.isPending}
            onPick={(c) => link.mutate(c.id)}
          />
        )}
        {rest.length > 0 && (
          <CandidateList
            title={suggested.length > 0 ? t('immich.picker.others') : t('immich.picker.everyone')}
            candidates={rest}
            currentId={currentId}
            busy={link.isPending}
            onPick={(c) => link.mutate(c.id)}
          />
        )}
        {list.data && list.data.total > candidates.length && (
          <Button variant="secondary" onClick={() => setLimit((n) => n + pageSize)} busy={list.isFetching}>
            {t('immich.picker.more')}
          </Button>
        )}
      </div>
    </Dialog>
  )
}

function CandidateList({
  title,
  candidates,
  currentId,
  busy,
  onPick,
}: {
  title: string
  candidates: ImmichCandidate[]
  currentId: string | null
  busy: boolean
  onPick: (c: ImmichCandidate) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="space-y-2">
      <h3 className="font-semibold">{title}</h3>
      <ul className="grid gap-2 sm:grid-cols-2">
        {candidates.map((c) => {
          const label = c.name || t('immich.picker.unnamed')
          const details = [
            c.birthDate ? t('immich.picker.born', { date: formatDay(c.birthDate) }) : '',
            c.linkedTo && c.id !== currentId ? t('immich.picker.linkedTo', { name: fullName(c.linkedTo) ?? t('person.unknown') }) : '',
            c.id === currentId ? t('immich.picker.current') : '',
          ].filter(Boolean)
          return (
            <li key={c.id}>
              <button
                type="button"
                disabled={busy || c.id === currentId}
                onClick={() => onPick(c)}
                className="flex w-full items-center gap-3 rounded-lg border border-slate-500 p-2 text-left hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-60 dark:border-slate-500 dark:hover:bg-slate-800"
              >
                <img
                  src={immichFaceUrl(c.id)}
                  alt=""
                  loading="lazy"
                  className="size-12 shrink-0 rounded-full object-cover"
                />
                <span className="min-w-0">
                  <span className={c.name ? 'block font-medium' : 'block italic'}>{label}</span>
                  {details.length > 0 && ' '}
                  {details.length > 0 && (
                    <span className="block text-sm text-slate-600 dark:text-slate-400">{details.join(' · ')}</span>
                  )}
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </div>
  )
}
