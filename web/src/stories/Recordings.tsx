import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { getMedia, listMedia, mediaFileUrl } from '../api/endpoints'
import type { MediaRef } from '../api/types'
import { AudioPlayer } from '../media/Players'

/** Players for the recordings of a story, each with its transcript. */
export function Recordings({ storyId }: { storyId: number }) {
  const owner = { entityType: 'story', entityId: storyId } as const
  const media = useQuery({
    queryKey: ['media', owner.entityType, owner.entityId],
    queryFn: ({ signal }) => listMedia(owner, signal),
  })
  const audio = (media.data ?? []).filter((m) => m.kind === 'audio')
  if (audio.length === 0) return null
  return (
    <div className="space-y-6">
      {audio.map((m) => (
        <Recording key={m.id} media={m} />
      ))}
    </div>
  )
}

function Recording({ media: m }: { media: MediaRef }) {
  const { t } = useTranslation()
  const detail = useQuery({ queryKey: ['media', m.id], queryFn: ({ signal }) => getMedia(m.id, signal) })
  const title = m.title || t('story.recording')
  return (
    <figure className="space-y-2 rounded-xl bg-surface shadow-sm border border-slate-200 p-4 dark:border-slate-800">
      <figcaption className="font-semibold">
        <Link to={`/media/${m.id}`} className="text-brand-700 underline dark:text-brand-100">
          {title}
        </Link>
      </figcaption>
      <AudioPlayer src={mediaFileUrl(m.id)} label={title} />
      {detail.data?.transcript && (
        <details open>
          <summary className="min-h-control cursor-pointer font-medium">{t('story.transcript')}</summary>
          <p className="mt-2 whitespace-pre-line">{detail.data.transcript}</p>
        </details>
      )}
    </figure>
  )
}
