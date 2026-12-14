import { useQuery } from '@tanstack/react-query'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { captionsUrl, getTranscript, mediaFileUrl } from '../api/endpoints'
import type { Media } from '../api/types'
import { AudioPlayer, VideoPlayer } from './Players'
import { TimedTranscript } from './TimedTranscript'

/**
 * A recording or video with its transcript: the timed one when there is
 * one, which also feeds the captions track, otherwise the plain text.
 */
export function RecordingPlayer({ media: m, label }: { media: Media; label: string }) {
  const { t } = useTranslation()
  const audio = useRef<HTMLAudioElement>(null)
  const video = useRef<HTMLVideoElement>(null)
  const transcript = useQuery({
    queryKey: ['media', 'transcript', m.id, m.segmentCount],
    queryFn: ({ signal }) => getTranscript(m.id, signal),
    enabled: m.segmentCount > 0,
  })
  // The segment count in the URL makes the browser fetch new captions
  // after an import instead of keeping the old track.
  const captions = `${captionsUrl(m.id)}?v=${m.segmentCount}`
  const segments = transcript.data?.segments ?? []
  return (
    <div className="space-y-3">
      {m.kind === 'video' ? (
        <VideoPlayer
          ref={video}
          src={mediaFileUrl(m.id)}
          label={label}
          captions={captions}
          captionsLabel={t('voice.captions')}
        />
      ) : (
        <AudioPlayer
          ref={audio}
          src={mediaFileUrl(m.id)}
          label={label}
          captions={captions}
          captionsLabel={t('voice.captions')}
        />
      )}
      {segments.length > 0 ? (
        <TimedTranscript segments={segments} player={m.kind === 'video' ? video : audio} />
      ) : (
        m.transcript && (
          <details open>
            <summary className="min-h-control cursor-pointer font-medium">{t('story.transcript')}</summary>
            <p className="mt-2 whitespace-pre-line">{m.transcript}</p>
          </details>
        )
      )}
    </div>
  )
}
