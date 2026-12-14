import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { deleteStory, getStory } from '../api/endpoints'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { Gallery } from '../media/Gallery'
import { UploadButton } from '../media/UploadButton'
import { VoiceRecorder } from '../media/VoiceRecorder'
import { CitationText } from '../sources/CitationEditor'
import { Recordings } from '../stories/Recordings'
import { StoryDialog } from '../stories/StoryDialog'
import { StorySection, StoryView } from '../stories/StoryView'
import { fullName } from '../lib/people'
import { NotFound } from './NotFound'

export function StoryPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const story = useQuery({ queryKey: ['stories', id], queryFn: ({ signal }) => getStory(id, signal) })
  const [editing, setEditing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const remove = useMutation({
    mutationFn: () => deleteStory(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['stories'] })
      navigate('/stories')
    },
  })

  if (story.error instanceof ApiError && story.error.status === 404) return <NotFound />
  if (story.isError) return <p role="alert">{t('common.loadFailed')}</p>
  if (story.isPending) return <p role="status">{t('app.loading')}</p>
  const s = story.data
  const owner = { entityType: 'story', entityId: s.id } as const

  return (
    <>
      <StoryView
        story={s}
        actions={
          <>
            <Button variant="secondary" onClick={() => setEditing(true)}>
              {t('common.edit')}
            </Button>
            <Button variant="ghost" onClick={() => setConfirmDelete(true)}>
              {t('story.delete')}
            </Button>
          </>
        }
      >
        <Recordings storyId={s.id} />
        <StorySection title={t('voice.recordForStory')}>
          <VoiceRecorder owner={owner} voiceOf={s.author ? { id: s.author.id, name: fullName(s.author) ?? t('person.unknown') } : undefined} />
        </StorySection>
        <StorySection title={t('story.media')} actions={<UploadButton owner={owner} />}>
          <Gallery owner={owner} />
        </StorySection>
        {s.citations.length > 0 && (
          <StorySection title={t('citation.sources')}>
            <ul className="space-y-1">
              {s.citations.map((c) => (
                <li key={`${c.citationId}-${c.field}`}>
                  <CitationText citation={c} />
                </li>
              ))}
            </ul>
          </StorySection>
        )}
      </StoryView>
      {editing && <StoryDialog story={s} onClose={() => setEditing(false)} />}
      <ConfirmDialog
        open={confirmDelete}
        title={t('story.delete')}
        message={t('story.deleteConfirm', { title: s.title })}
        confirmLabel={t('common.delete')}
        busy={remove.isPending}
        error={remove.error ? t('common.deleteFailed', { message: remove.error.message }) : null}
        onConfirm={() => remove.mutate()}
        onClose={() => setConfirmDelete(false)}
      />
    </>
  )
}
