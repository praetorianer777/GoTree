import { useMutation } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { copyLinkedMedia } from '../api/endpoints'
import type { Media } from '../api/types'
import { Button } from '../components/Button'
import { immichError } from './errors'

/**
 * On a photo linked from Immich: says that GoTree keeps only a reference,
 * and lets editors keep a copy in GoTree from now on.
 */
export function LinkedMediaNote({
  media,
  canEdit,
  onCopied,
}: {
  media: Media
  canEdit: boolean
  onCopied: (m: Media) => void
}) {
  const { t } = useTranslation()
  const copy = useMutation({
    mutationFn: () => copyLinkedMedia(media.id),
    onSuccess: (res) => onCopied(res.media),
  })
  if (media.storage !== 'immich') {
    if (!copy.isSuccess) return null
    return (
      <p role="status" className="font-medium text-green-800 dark:text-green-300">
        {t('immich.media.copied')}
        {copy.data.preview && ` ${t('immich.photos.previewUsed')}`}
      </p>
    )
  }
  return (
    <div className="space-y-2 rounded-lg border border-slate-200 p-3 dark:border-slate-800">
      <p className="text-slate-700 dark:text-slate-300">{t('immich.media.linked')}</p>
      {canEdit && (
        <Button variant="secondary" busy={copy.isPending} onClick={() => copy.mutate()}>
          {t('immich.media.keepCopy')}
        </Button>
      )}
      {copy.isError && (
        <p role="alert" className="font-medium text-red-700 dark:text-red-400">
          {immichError(t, copy.error)}
        </p>
      )}
    </div>
  )
}

/** In place of a linked photo Immich cannot give right now. */
export function ImmichUnavailable({
  canEdit,
  onRetry,
  onUnlink,
}: {
  canEdit: boolean
  onRetry: () => void
  onUnlink: () => void
}) {
  const { t } = useTranslation()
  return (
    <div className="flex min-h-48 flex-col items-center justify-center gap-3 rounded-lg border border-dashed border-slate-400 bg-slate-50 p-6 text-center dark:border-slate-600 dark:bg-slate-900">
      <p role="status" className="font-medium">
        {t('media.immichUnavailable')}
      </p>
      <p className="text-sm text-slate-600 dark:text-slate-400">{t('immich.media.unavailableHint')}</p>
      <div className="flex flex-wrap justify-center gap-2">
        <Button variant="secondary" onClick={onRetry}>
          {t('immich.media.retry')}
        </Button>
        {canEdit && (
          <Button variant="ghost" onClick={onUnlink}>
            {t('immich.media.unlink')}
          </Button>
        )}
      </div>
    </div>
  )
}
