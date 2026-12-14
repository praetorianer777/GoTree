import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { getAuthState } from '../api/client'
import { listVoices } from '../api/endpoints'
import { RecordingList } from '../stories/Recordings'
import { VoiceRecorder } from './VoiceRecorder'

/**
 * The recordings in which a person speaks, apart from those that only
 * mention them, with a recorder for a new one.
 */
export function PersonVoices({ personId, name }: { personId: number; name: string }) {
  const { t } = useTranslation()
  const voices = useQuery({
    queryKey: ['media', 'voices', personId],
    queryFn: ({ signal }) => listVoices(personId, signal),
  })
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const canEdit = auth.data?.tree?.role === 'owner' || auth.data?.tree?.role === 'editor'
  const items = voices.data ?? []
  return (
    <div className="space-y-4">
      {voices.isSuccess && items.length === 0 && (
        <p className="text-slate-600 dark:text-slate-400">{t('voice.personNone', { name })}</p>
      )}
      {items.length > 0 && <RecordingList items={items} />}
      {canEdit && <VoiceRecorder owner={null} voiceOf={{ id: personId, name }} />}
    </div>
  )
}
