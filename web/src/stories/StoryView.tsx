import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Story } from '../api/types'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { fullName } from '../lib/people'
import { usePersonHref } from '../lib/personHref'
import { Markdown } from './Markdown'
import { linkLabel, storyMeta } from './storyText'

interface Props {
  story: Story
  /** Buttons next to the title. */
  actions?: ReactNode
  /** Sections between the text and the people it is about, e.g. the recording. */
  children?: ReactNode
}

/** A story as people read it: title, what and when, the text and whom it is about. */
export function StoryView({ story: s, actions, children }: Props) {
  const { t } = useTranslation()
  const href = usePersonHref()
  return (
    <Page width="text" as="article" className="space-y-8">
      <header className="space-y-2">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <PageHeading title={s.title}>{s.title}</PageHeading>
            <p className="mt-1 text-slate-700 dark:text-slate-300">
              {[storyMeta(t, s), s.place?.fullName ?? '', s.privacy === 'private' ? t('story.privacy.private') : '']
                .filter(Boolean)
                .join(' · ')}
            </p>
            {s.author && (
              <p className="text-slate-700 dark:text-slate-300">
                {t('story.toldBy')}{' '}
                <Link to={href(s.author.id)} className="font-medium text-brand-700 underline dark:text-brand-100">
                  {fullName(s.author) ?? t('person.unknown')}
                </Link>
              </p>
            )}
          </div>
          {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
        </div>
      </header>

      {s.text ? <Markdown text={s.text} /> : <p className="text-slate-600 dark:text-slate-400">{t('story.noText')}</p>}

      {children}

      {s.links.length > 0 && (
        <StorySection title={t('story.about')}>
          <ul className="space-y-1">
            {s.links.map((l) => (
              <li key={`${l.entityType}:${l.entityId}`}>
                {l.persons[0] ? (
                  <Link
                    to={href(l.persons[0].id)}
                    className="inline-flex min-h-control items-center font-medium text-brand-700 underline dark:text-brand-100"
                  >
                    {linkLabel(t, l)}
                  </Link>
                ) : (
                  linkLabel(t, l)
                )}
              </li>
            ))}
          </ul>
        </StorySection>
      )}
    </Page>
  )
}

export function StorySection({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {title}
        </h2>
        {actions}
      </div>
      {children}
    </section>
  )
}
