import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { listStories } from '../api/endpoints'
import type { PersonRef } from '../api/types'
import { Button } from '../components/Button'
import { SelectField } from '../components/Field'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { TextField } from '../components/TextField'
import { useDebounced } from '../hooks/useDebounced'
import { PersonPicker } from '../people/PersonPicker'
import { StoryDialog } from '../stories/StoryDialog'
import { StoryList } from '../stories/StoryList'
import { storyKinds, storyMoods } from '../stories/storyText'

export function StoriesPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [query, setQuery] = useState('')
  const [person, setPerson] = useState<PersonRef | null>(null)
  const [kind, setKind] = useState('')
  const [mood, setMood] = useState('')
  const [year, setYear] = useState('')
  const [creating, setCreating] = useState(false)
  const q = useDebounced(query.trim())
  const y = useDebounced(/^-?\d{1,4}$/.test(year.trim()) ? Number(year.trim()) : 0)
  const filter = { q, person: person?.id ?? 0, kind, mood, year: y }
  const list = useQuery({ queryKey: ['stories', 'list', filter], queryFn: ({ signal }) => listStories(filter, signal) })
  const items = list.data ?? []
  const filtered = q !== '' || filter.person !== 0 || kind !== '' || mood !== '' || y !== 0

  return (
    <Page width="list" className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <PageHeading title={t('nav.stories')}>{t('nav.stories')}</PageHeading>
        <Button onClick={() => setCreating(true)}>+ {t('story.new')}</Button>
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('story.intro')}</p>
      <search className="block max-w-3xl space-y-3" aria-label={t('story.filters')}>
        <TextField
          label={t('story.search')}
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-describedby="story-status"
        />
        <PersonPicker label={t('story.filterPerson')} value={person} onChange={setPerson} />
        <div className="grid gap-3 sm:grid-cols-3">
          <SelectField label={t('story.kind')} value={kind} onChange={(e) => setKind(e.target.value)}>
            <option value="">{t('story.all')}</option>
            {storyKinds.map((k) => (
              <option key={k} value={k}>
                {t(`story.kinds.${k}`)}
              </option>
            ))}
          </SelectField>
          <SelectField label={t('story.mood')} value={mood} onChange={(e) => setMood(e.target.value)}>
            <option value="">{t('story.all')}</option>
            {storyMoods
              .filter((m) => m !== '')
              .map((m) => (
                <option key={m} value={m}>
                  {t(`story.moods.${m}`)}
                </option>
              ))}
          </SelectField>
          <TextField label={t('story.year')} inputMode="numeric" value={year} onChange={(e) => setYear(e.target.value)} />
        </div>
      </search>
      <p id="story-status" role="status" className="text-sm text-slate-600 dark:text-slate-400">
        {list.isPending
          ? t('common.searching')
          : list.isError
            ? t('common.loadFailed')
            : items.length === 0 && !filtered
              ? t('story.none')
              : t('story.count', { count: items.length })}
      </p>
      {items.length > 0 && <StoryList stories={items} />}
      {creating && <StoryDialog onClose={() => setCreating(false)} onSaved={(s) => navigate(`/stories/${s.id}`)} />}
    </Page>
  )
}
