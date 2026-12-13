import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { thumbUrl } from '../api/endpoints'
import type { MediaRef } from '../api/types'

/**
 * A photo's thumbnail that turns into a short note when it cannot be
 * loaded, e.g. a photo linked from Immich while Immich is offline.
 */
export function MediaThumb({
  media,
  size,
  className,
}: {
  media: Pick<MediaRef, 'id' | 'storage'>
  size: 128 | 256 | 512 | 1024
  className: string
}) {
  const { t } = useTranslation()
  const src = thumbUrl(media.id, size)
  const [failed, setFailed] = useState<string | null>(null)
  if (failed === src) {
    return (
      <span
        className={`${className} flex items-center justify-center p-2 text-center text-sm text-slate-700 dark:text-slate-300`}
      >
        {media.storage === 'immich' ? t('media.immichUnavailable') : t('media.thumbUnavailable')}
      </span>
    )
  }
  return <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} className={className} />
}
