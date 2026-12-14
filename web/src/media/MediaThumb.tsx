import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { thumbUrl } from '../api/endpoints'
import type { MediaRef } from '../api/types'

/**
 * A photo's thumbnail that turns into a short note when it cannot be
 * loaded, e.g. a photo linked from Immich while Immich is offline. A
 * compact thumbnail, too small for the note, shows a mark instead and keeps
 * the note for screen readers and as a tooltip.
 */
export function MediaThumb({
  media,
  size,
  regionId,
  compact = false,
  className,
}: {
  media: Pick<MediaRef, 'id' | 'storage'>
  size: 128 | 256 | 512 | 1024
  regionId?: number | null
  compact?: boolean
  className: string
}) {
  const { t } = useTranslation()
  const src = thumbUrl(media.id, size, regionId)
  const [failed, setFailed] = useState<string | null>(null)
  if (failed === src) {
    const note = media.storage === 'immich' ? t('media.immichUnavailable') : t('media.thumbUnavailable')
    if (compact) {
      return (
        <span
          title={note}
          data-thumb-unavailable=""
          className={`${className} flex items-center justify-center border border-dashed border-slate-400 bg-slate-100 text-slate-600 dark:border-slate-600 dark:bg-slate-800 dark:text-slate-300`}
        >
          <svg
            aria-hidden="true"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            className="size-5"
          >
            <path
              d="M3 3l18 18M21 15V5a2 2 0 0 0-2-2H9M3 7v12a2 2 0 0 0 2 2h12"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <path d="M3 17l5-5 4 4" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
          <span className="sr-only">{note}</span>
        </span>
      )
    }
    return (
      <span
        data-thumb-unavailable=""
        className={`${className} flex items-center justify-center p-2 text-center text-sm text-slate-700 dark:text-slate-300`}
      >
        {note}
      </span>
    )
  }
  return <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} className={className} />
}
