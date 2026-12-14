import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { getAuthState } from '../api/client'
import { getPersonImmich, immichFaceUrl, unlinkImmich } from '../api/endpoints'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { immichError } from './errors'
import { ImmichPhotos } from './ImmichPhotos'
import { ImmichPicker } from './ImmichPicker'

/**
 * "Photos in Immich" on the person page: the link to a person in Immich and
 * their photos, loaded through GoTree. Shown only once Immich is set up.
 */
export function PersonImmich({ personId, name }: { personId: number; name: string }) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const [picking, setPicking] = useState(false)
  const [unlinking, setUnlinking] = useState(false)
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const canEdit = auth.data?.tree?.role === 'owner' || auth.data?.tree?.role === 'editor'
  const state = useQuery({
    queryKey: ['person-immich', personId],
    queryFn: ({ signal }) => getPersonImmich(personId, signal),
  })
  const unlink = useMutation({
    mutationFn: () => unlinkImmich(personId),
    onSuccess: () => {
      setUnlinking(false)
      void queryClient.invalidateQueries({ queryKey: ['person-immich', personId] })
    },
  })

  if (!state.data?.configured) return null
  const link = state.data.link

  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {t('immich.person.title')}
        </h2>
        {canEdit && (
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setPicking(true)}>
              {link ? t('immich.person.changeLink') : t('immich.person.link')}
            </Button>
            {link && (
              <Button variant="ghost" onClick={() => setUnlinking(true)}>
                {t('immich.person.unlink')}
              </Button>
            )}
          </div>
        )}
      </div>
      {link ? (
        <>
          <div className="flex items-center gap-3">
            <img
              src={immichFaceUrl(link.immichPersonId)}
              alt=""
              className="size-12 shrink-0 rounded-full object-cover"
            />
            <p className="text-slate-700 dark:text-slate-300">
              {link.immichName
                ? t('immich.person.linkedTo', { name: link.immichName })
                : t('immich.person.linkedToUnnamed')}
            </p>
          </div>
          <ImmichPhotos personId={personId} canEdit={canEdit} />
        </>
      ) : (
        <p className="text-slate-600 dark:text-slate-400">{t('immich.person.notLinked')}</p>
      )}
      {picking && (
        <ImmichPicker
          personId={personId}
          name={name}
          currentId={link?.immichPersonId ?? null}
          onClose={() => setPicking(false)}
          onLinked={() => {
            setPicking(false)
            void queryClient.invalidateQueries({ queryKey: ['person-immich', personId] })
          }}
        />
      )}
      <ConfirmDialog
        open={unlinking}
        title={t('immich.person.unlinkTitle')}
        message={t('immich.person.unlinkConfirm', { name })}
        confirmLabel={t('immich.person.unlink')}
        busy={unlink.isPending}
        error={unlink.error ? immichError(t, unlink.error) : null}
        onConfirm={() => unlink.mutate()}
        onClose={() => setUnlinking(false)}
      />
    </section>
  )
}
