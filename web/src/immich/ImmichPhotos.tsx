import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { addImmichPhotos, immichPortrait, immichPreviewUrl, listImmichPhotos } from '../api/endpoints'
import type { ImmichAddResult, ImmichPhoto } from '../api/types'
import { Button } from '../components/Button'
import { formatDay } from '../lib/format'
import { immichError, immichErrorText } from './errors'

const pageSize = 24

/**
 * The person's photos in Immich, a page at a time. Editors pick some and add
 * them to the person: linked by default, so the photo stays in Immich and
 * GoTree keeps only a reference, or kept as a copy in GoTree.
 */
export function ImmichPhotos({ personId, canEdit }: { personId: number; canEdit: boolean }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState<string[]>([])
  const [keepCopy, setKeepCopy] = useState(false)
  const [report, setReport] = useState<ImmichAddResult[] | null>(null)
  const photos = useQuery({
    queryKey: ['immich-photos', personId, page],
    queryFn: ({ signal }) => listImmichPhotos(personId, page, pageSize, signal),
    placeholderData: keepPreviousData,
  })
  const afterImport = () => {
    void queryClient.invalidateQueries({ queryKey: ['immich-photos', personId] })
    void queryClient.invalidateQueries({ queryKey: ['media'] })
    void queryClient.invalidateQueries({ queryKey: ['person', personId] })
  }
  const add = useMutation({
    mutationFn: () => addImmichPhotos(personId, selected, keepCopy),
    onMutate: () => setReport(null),
    onSuccess: (res) => {
      setReport(res.results)
      setSelected(res.results.filter((r) => r.code).map((r) => r.assetId))
      afterImport()
    },
  })
  const portrait = useMutation({
    mutationFn: () => immichPortrait(personId, selected[0] ?? ''),
    onMutate: () => setReport(null),
    onSuccess: () => {
      setSelected([])
      afterImport()
      void queryClient.invalidateQueries({ queryKey: ['persons'] })
    },
  })

  if (photos.isPending) return <p role="status">{t('app.loading')}</p>
  if (photos.isError) {
    return (
      <p role="alert" className="font-medium text-red-700 dark:text-red-400">
        {immichError(t, photos.error)}
      </p>
    )
  }
  const data = photos.data
  if (data.photos.length === 0) return <p className="text-slate-600 dark:text-slate-400">{t('immich.photos.none')}</p>
  const toggle = (id: string) => setSelected((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s, id]))
  const failed = report?.filter((r) => r.code) ?? []
  const done = report?.filter((r) => !r.code) ?? []
  const linked = done.filter((r) => r.linked)
  const copied = done.filter((r) => !r.linked)

  return (
    <div className="space-y-3">
      <p className="text-sm text-slate-600 dark:text-slate-400">{t(data.hasNext ? 'immich.photos.countMore' : 'immich.photos.count', { count: data.total })}</p>
      {canEdit && (
        <div className="flex flex-wrap items-center gap-2">
          <Button disabled={selected.length === 0} busy={add.isPending} onClick={() => add.mutate()}>
            {t('immich.photos.add', { count: selected.length })}
          </Button>
          <label className="inline-flex min-h-control items-center gap-2 px-1">
            <input
              type="checkbox"
              checked={keepCopy}
              onChange={(e) => setKeepCopy(e.target.checked)}
              className="size-5 shrink-0 accent-brand-700"
            />
            {t('immich.photos.keepCopy')}
          </label>
          <Button
            variant="secondary"
            disabled={selected.length !== 1}
            busy={portrait.isPending}
            onClick={() => portrait.mutate()}
          >
            {t('immich.photos.portrait')}
          </Button>
          {selected.length > 0 && (
            <Button variant="ghost" onClick={() => setSelected([])}>
              {t('immich.photos.clear')}
            </Button>
          )}
        </div>
      )}
      <div aria-live="polite" className="space-y-1">
        {linked.length > 0 && (
          <p className="font-medium text-green-800 dark:text-green-300">
            {t('immich.photos.linked', { count: linked.length })}
          </p>
        )}
        {copied.length > 0 && (
          <p className="font-medium text-green-800 dark:text-green-300">
            {t('immich.photos.copied', { count: copied.length })}
            {copied.some((r) => r.preview) && ` ${t('immich.photos.previewUsed')}`}
          </p>
        )}
        {failed.length > 0 && (
          <div className="font-medium text-red-700 dark:text-red-400">
            <p>{t('immich.photos.failed', { count: failed.length })}</p>
            <ul className="list-disc pl-6">
              {[...new Set(failed.map((r) => immichErrorText(t, r.code ?? '', r.permission)))].map((msg) => (
                <li key={msg}>{msg}</li>
              ))}
            </ul>
          </div>
        )}
        {portrait.isSuccess && (
          <p className="font-medium text-green-800 dark:text-green-300">{t('immich.photos.portraitSet')}</p>
        )}
        {(add.isError || portrait.isError) && (
          <p role="alert" className="font-medium text-red-700 dark:text-red-400">
            {immichError(t, add.error ?? portrait.error)}
          </p>
        )}
      </div>
      {/* Like the gallery, columns follow the section's width: it sits in the
          person page's side column on wide screens. Tiles carry a checkbox
          and a file name, so they stay wider than gallery tiles. */}
      <div className="@container">
        <ul
          className="grid grid-cols-2 gap-2 @lg:grid-cols-3 @2xl:grid-cols-4 @5xl:grid-cols-6"
          aria-busy={photos.isFetching || undefined}
        >
          {data.photos.map((p) => (
            <li key={p.id}>
              <PhotoTile photo={p} canEdit={canEdit} checked={selected.includes(p.id)} onToggle={() => toggle(p.id)} />
            </li>
          ))}
        </ul>
      </div>
      {(page > 1 || data.hasNext) && (
        <nav aria-label={t('immich.photos.pages')} className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" disabled={page === 1} onClick={() => setPage((p) => p - 1)}>
            {t('immich.photos.previous')}
          </Button>
          <span className="px-2 text-sm">{t('immich.photos.page', { page })}</span>
          <Button variant="secondary" disabled={!data.hasNext} onClick={() => setPage((p) => p + 1)}>
            {t('immich.photos.next')}
          </Button>
        </nav>
      )}
    </div>
  )
}

function PhotoTile({
  photo,
  canEdit,
  checked,
  onToggle,
}: {
  photo: ImmichPhoto
  canEdit: boolean
  checked: boolean
  onToggle: () => void
}) {
  const { t } = useTranslation()
  const label = [photo.fileName, photo.takenAt ? formatDay(photo.takenAt) : ''].filter(Boolean).join(', ')
  const image = (
    <img src={immichPreviewUrl(photo.id)} alt="" loading="lazy" className="aspect-square w-full object-cover" />
  )
  return (
    <div
      className={[
        'overflow-hidden rounded-lg border bg-slate-50 dark:bg-slate-900',
        checked
          ? 'border-brand-700 ring-2 ring-brand-700 dark:border-brand-100 dark:ring-brand-100'
          : 'border-slate-200 dark:border-slate-800',
      ].join(' ')}
    >
      {canEdit ? (
        <label className="block cursor-pointer">
          {image}
          <span className="flex items-center gap-2 px-2 py-1 text-sm">
            <input type="checkbox" checked={checked} onChange={onToggle} className="size-5 shrink-0 accent-brand-700" />
            <span className="truncate">{label}</span>
          </span>
        </label>
      ) : (
        <>
          {image}
          <span className="block truncate px-2 py-1 text-sm">{label}</span>
        </>
      )}
      {photo.mediaId && (
        <Link
          to={`/media/${photo.mediaId}`}
          className="block px-2 pb-1 text-sm font-medium text-brand-700 underline underline-offset-4 dark:text-brand-100"
        >
          {photo.linked ? t('immich.photos.inTreeLinked') : t('immich.photos.inTreeCopied')}
          <span className="sr-only">: {photo.fileName}</span>
        </Link>
      )}
    </div>
  )
}
