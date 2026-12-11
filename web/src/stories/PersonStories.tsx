import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { listStories } from '../api/endpoints'
import type { PersonRef } from '../api/types'
import { Button } from '../components/Button'
import { StoryDialog } from './StoryDialog'
import { StoryList } from './StoryList'

/** The stories about or by a person, in date order, for their page. */
export function PersonStories({ person }: { person: PersonRef }) {
  const { t } = useTranslation()
  const [creating, setCreating] = useState(false)
  const list = useQuery({
    queryKey: ['stories', 'person', person.id],
    queryFn: ({ signal }) => listStories({ person: person.id }, signal),
  })
  return (
    <div className="space-y-3">
      {list.isError && <p role="alert">{t('common.loadFailed')}</p>}
      {list.data && list.data.length === 0 && <p className="text-slate-600 dark:text-slate-400">{t('story.personNone')}</p>}
      {list.data && list.data.length > 0 && <StoryList stories={list.data} excerpts={false} />}
      <Button variant="secondary" onClick={() => setCreating(true)}>
        + {t('story.new')}
      </Button>
      {creating && <StoryDialog about={person} onClose={() => setCreating(false)} />}
    </div>
  )
}
