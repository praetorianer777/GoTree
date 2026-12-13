import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { StoryRef } from '../api/types'
import { fullName } from '../lib/people'
import { useStoryHref } from './storyHref'
import { storyMeta } from './storyText'

export function StoryList({ stories, excerpts = true }: { stories: StoryRef[]; excerpts?: boolean }) {
  const { t } = useTranslation()
  const href = useStoryHref()
  return (
    <ul className="gt-list-columns divide-y divide-slate-200 rounded-xl bg-surface shadow-sm border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
      {stories.map((s) => (
        <li key={s.id}>
          <Link to={href(s.id)} className="block min-h-16 px-4 py-3 hover:bg-slate-50 dark:hover:bg-slate-900">
            <span className="block font-medium text-brand-700 underline dark:text-brand-100">{s.title}</span>
            <span className="block text-sm text-slate-600 dark:text-slate-400">
              {[
                storyMeta(t, s),
                s.author ? t('story.by', { name: fullName(s.author) ?? t('person.unknown') }) : '',
                s.hasRecording ? t('story.hasRecording') : '',
                s.privacy === 'private' ? t('story.privacy.private') : '',
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
            {excerpts && s.excerpt && <span className="mt-1 block text-slate-700 dark:text-slate-300">{s.excerpt}</span>}
          </Link>
        </li>
      ))}
    </ul>
  )
}
