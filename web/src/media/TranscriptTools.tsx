import { useMutation, useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ApiError } from '../api/client'
import {
  addVoice,
  captionsUrl,
  deleteTranscript,
  getTranscript,
  importTranscript,
  removeVoice,
  setSpeaker,
} from '../api/endpoints'
import type { Media, PersonRef } from '../api/types'
import { ActionError } from '../components/ActionError'
import { Button } from '../components/Button'
import { fullName } from '../lib/people'
import { PersonPicker } from '../people/PersonPicker'

const linkClass = 'text-brand-700 underline underline-offset-4 dark:text-brand-100'

/**
 * Import a timed transcript (WebVTT, SRT or Whisper JSON) from a file,
 * download it as WebVTT, or remove it.
 */
export function TranscriptImport({ media: m, onChanged }: { media: Media; onChanged: () => void }) {
  const { t } = useTranslation()
  const id = useId()
  const [count, setCount] = useState<number | null>(null)
  const upload = useMutation({
    mutationFn: async (file: File) => importTranscript(m.id, await file.text()),
    onSuccess: (tr) => {
      setCount(tr.segments.length)
      onChanged()
    },
  })
  const remove = useMutation({
    mutationFn: () => deleteTranscript(m.id),
    onSuccess: () => {
      setCount(null)
      onChanged()
    },
  })
  const error =
    upload.error instanceof ApiError ? (upload.error.fields.transcript ?? upload.error.message) : upload.error?.message
  return (
    <div className="space-y-2">
      <p className="text-sm text-slate-700 dark:text-slate-300">{t('voice.importHint')}</p>
      <div className="flex flex-wrap items-center gap-3">
        <input
          id={id}
          type="file"
          accept=".vtt,.srt,.json,text/vtt,application/x-subrip,application/json"
          className="peer sr-only"
          disabled={upload.isPending}
          onChange={(e) => {
            const file = e.target.files?.[0]
            e.target.value = ''
            if (file) upload.mutate(file)
          }}
        />
        <label
          htmlFor={id}
          className="inline-flex min-h-control cursor-pointer items-center rounded-lg border border-slate-500 px-4 font-medium hover:bg-slate-100 peer-focus-visible:outline peer-focus-visible:outline-3 peer-focus-visible:outline-brand-500 peer-disabled:opacity-60 dark:border-slate-500 dark:hover:bg-slate-800"
        >
          {t('voice.import')}
        </label>
        {m.segmentCount > 0 && (
          <>
            <a href={`${captionsUrl(m.id)}?download=1`} className={linkClass}>
              {t('voice.downloadVtt')}
            </a>
            <Button variant="ghost" busy={remove.isPending} onClick={() => remove.mutate()}>
              {t('voice.removeTimed')}
            </Button>
          </>
        )}
      </div>
      <p role="status" className="text-sm text-slate-600 dark:text-slate-400">
        {upload.isPending ? t('voice.importing') : count !== null ? t('voice.imported', { count }) : ''}
      </p>
      {error && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t('voice.importFailed', { message: error })}
        </p>
      )}
      <ActionError errors={[remove.error]} />
    </div>
  )
}

/** Whose voices the recording keeps, separate from whom it mentions. */
export function Voices({ media: m, onChanged }: { media: Media; onChanged: (m?: Media) => void }) {
  const { t } = useTranslation()
  const [adding, setAdding] = useState<PersonRef | null>(null)
  const add = useMutation({
    mutationFn: (p: PersonRef) => addVoice(m.id, p.id),
    onSuccess: (u) => {
      setAdding(null)
      onChanged(u)
    },
  })
  const remove = useMutation({
    mutationFn: (p: PersonRef) => removeVoice(m.id, p.id),
    onSuccess: () => onChanged(),
  })
  return (
    <div className="space-y-2">
      {m.voices.length === 0 && <p className="text-sm text-slate-600 dark:text-slate-400">{t('voice.noVoices')}</p>}
      <ul className="space-y-2">
        {m.voices.map((p) => (
          <li key={p.id} className="flex flex-wrap items-center justify-between gap-2">
            <Link to={`/people/${p.id}`} className={linkClass}>
              {fullName(p) ?? t('person.unknown')}
            </Link>
            <Button variant="ghost" onClick={() => remove.mutate(p)}>
              {t('common.remove')}
              <span className="sr-only">: {fullName(p)}</span>
            </Button>
          </li>
        ))}
      </ul>
      <PersonPicker
        label={t('voice.addVoice')}
        value={adding}
        exclude={m.voices.map((p) => p.id)}
        onChange={(p) => {
          setAdding(p)
          if (p) add.mutate(p)
        }}
      />
      <ActionError errors={[add.error, remove.error]} />
    </div>
  )
}

/** Says who each speaker name of an imported transcript is. */
export function Speakers({ media: m, onChanged }: { media: Media; onChanged: () => void }) {
  const { t } = useTranslation()
  const transcript = useQuery({
    queryKey: ['media', 'transcript', m.id, m.segmentCount],
    queryFn: ({ signal }) => getTranscript(m.id, signal),
    enabled: m.segmentCount > 0,
  })
  const set = useMutation({
    mutationFn: ({ speaker, person }: { speaker: string; person: PersonRef | null }) =>
      setSpeaker(m.id, speaker, person?.id ?? null),
    onSuccess: () => onChanged(),
  })
  const speakers = new Map<string, PersonRef | null>()
  for (const s of transcript.data?.segments ?? []) {
    if (s.speaker && !speakers.has(s.speaker)) speakers.set(s.speaker, s.speakerPerson)
  }
  if (speakers.size === 0) return null
  return (
    <>
      <ul className="space-y-3">
        {[...speakers].map(([speaker, person]) => (
          <li key={speaker} className="space-y-1">
            {person ? (
              <p className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  {t('voice.speakerIs', { speaker })}{' '}
                  <Link to={`/people/${person.id}`} className={linkClass}>
                    {fullName(person) ?? t('person.unknown')}
                  </Link>
                </span>
                <Button variant="ghost" onClick={() => set.mutate({ speaker, person: null })}>
                  {t('common.remove')}
                  <span className="sr-only">: {speaker}</span>
                </Button>
              </p>
            ) : (
              <PersonPicker
                label={t('voice.whoIsSpeaker', { speaker })}
                value={null}
                onChange={(p) => {
                  if (p) set.mutate({ speaker, person: p })
                }}
              />
            )}
          </li>
        ))}
      </ul>
      <ActionError errors={[set.error]} />
    </>
  )
}
