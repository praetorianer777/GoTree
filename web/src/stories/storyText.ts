import type { TFunction } from 'i18next'
import type { StoryKind, StoryLink, StoryMood } from '../api/types'
import { fullName } from '../lib/people'
import { gedcomDate } from '../lib/gedcomDate'

export const storyKinds: StoryKind[] = ['diary', 'memory', 'anecdote', 'other']
export const storyMoods: StoryMood[] = ['', 'positive', 'negative', 'informative']

/** "Diary · 12 JUN 1975 · Positive" */
export function storyMeta(t: TFunction, s: { kind: StoryKind; date: string; mood: StoryMood }): string {
  return [t(`story.kinds.${s.kind}`), gedcomDate(t, s.date), s.mood ? t(`story.moods.${s.mood}`) : ''].filter(Boolean).join(' · ')
}

/** What a link points at, e.g. "Marriage of Anna Weber and Paul Weber, 1950". */
export function linkLabel(t: TFunction, l: StoryLink): string {
  const names = l.persons.map((p) => fullName(p) ?? t('person.unknown'))
  const who = names.length > 0 ? names.join(` ${t('onThisDay.and')} `) : t('person.unknown')
  if (l.entityType === 'person') return who
  if (l.entityType === 'family') return t('story.linkFamily', { names: who })
  const [tag = '', custom = ''] = (l.eventType ?? '').split(':')
  const what = custom || t(`eventType.${tag}`, { defaultValue: tag })
  return [t('story.linkEvent', { event: what, names: who }), gedcomDate(t, l.eventDate ?? '')].filter(Boolean).join(', ')
}
