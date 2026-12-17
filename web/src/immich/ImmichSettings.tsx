import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { deleteImmichSettings, getImmichSettings, saveImmichSettings, testImmich } from '../api/endpoints'
import type { ImmichSettings as Settings, ImmichTestResult } from '../api/types'
import { FormError } from '../auth/FormError'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { TextField } from '../components/TextField'
import { immichError } from './errors'

/** The Immich server of the tree: its address and an API key that stays on the server. */
export function ImmichSettings() {
  const { t } = useTranslation()
  const id = useId()
  const settings = useQuery({ queryKey: ['immich-settings'], queryFn: ({ signal }) => getImmichSettings(signal) })

  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {t('immich.settings.title')}
        </h2>
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('immich.settings.intro')}</p>
      {settings.isPending && <p role="status">{t('app.loading')}</p>}
      {settings.isError && <p role="alert">{t('common.loadFailed')}</p>}
      {settings.data &&
        (settings.data.canManage && (settings.data.configured || settings.data.canChangeUrl) ? (
          <ImmichForm settings={settings.data} />
        ) : (
          <p className="text-slate-700 dark:text-slate-300">
            {settings.data.configured
              ? t('immich.settings.configuredReadOnly')
              : settings.data.canManage
                ? t('immich.settings.notConfiguredOwner')
                : t('immich.settings.notConfiguredReadOnly')}
          </p>
        ))}
    </section>
  )
}

function ImmichForm({ settings }: { settings: Settings }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [url, setUrl] = useState(settings.url ?? '')
  const [apiKey, setApiKey] = useState('')
  const [removing, setRemoving] = useState(false)
  const [tested, setTested] = useState<ImmichTestResult | null>(null)
  const refresh = (next?: Settings) => {
    if (next) queryClient.setQueryData(['immich-settings'], next)
    void queryClient.invalidateQueries({ queryKey: ['immich-settings'] })
    void queryClient.invalidateQueries({ queryKey: ['person-immich'] })
  }
  const save = useMutation({
    mutationFn: () => saveImmichSettings({ url, apiKey }),
    onSuccess: (next) => {
      setApiKey('')
      setTested(null)
      refresh(next)
    },
  })
  const test = useMutation({ mutationFn: testImmich, onSuccess: setTested, onMutate: () => setTested(null) })
  const remove = useMutation({
    mutationFn: deleteImmichSettings,
    onSuccess: () => {
      setRemoving(false)
      setUrl('')
      setTested(null)
      refresh()
    },
  })
  const fields = save.error instanceof ApiError ? save.error.fields : {}
  const formError =
    save.error && Object.keys(fields).length === 0 ? t('common.saveFailed', { message: save.error.message }) : null
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }

  return (
    <>
      <form onSubmit={submit} noValidate className="max-w-xl space-y-4">
        <FormError message={formError} />
        <TextField
          label={t('immich.settings.url')}
          hint={settings.canChangeUrl ? t('immich.settings.urlHint') : t('immich.settings.urlAdminOnly')}
          readOnly={!settings.canChangeUrl}
          type="url"
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          error={fields.url}
        />
        <TextField
          label={t('immich.settings.apiKey')}
          hint={
            settings.keyHint
              ? t('immich.settings.apiKeyKeep', { hint: settings.keyHint })
              : t('immich.settings.apiKeyHint')
          }
          type="password"
          autoComplete="new-password"
          spellCheck={false}
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          error={fields.apiKey}
        />
        <div className="rounded-lg border border-slate-200 bg-slate-50 px-4 py-3 text-sm dark:border-slate-800 dark:bg-slate-900">
          <p className="font-medium">{t('immich.settings.permissions')}</p>
          <ul className="mt-1 flex flex-wrap gap-x-3 gap-y-1">
            {settings.permissions.map((p) => (
              <li key={p}>
                <code>{p}</code>
              </li>
            ))}
          </ul>
          <p className="mt-1 text-slate-700 dark:text-slate-300">
            {t('immich.settings.optionalPermission', { permission: settings.optionalPermission })}
          </p>
        </div>
        <p role="status" className="text-sm text-slate-700 dark:text-slate-300">
          {settings.configured
            ? t('immich.settings.keySet', { hint: settings.keyHint ?? '' })
            : t('immich.settings.notConfigured')}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button type="submit" busy={save.isPending}>
            {t('common.save')}
          </Button>
          {settings.configured && (
            <>
              <Button type="button" variant="secondary" busy={test.isPending} onClick={() => test.mutate()}>
                {t('immich.settings.test')}
              </Button>
              <Button type="button" variant="ghost" onClick={() => setRemoving(true)}>
                {t('immich.settings.remove')}
              </Button>
            </>
          )}
        </div>
      </form>
      <div aria-live="polite">
        {test.isError && <p className="font-medium text-red-700 dark:text-red-400">{immichError(t, test.error)}</p>}
        {tested && <TestResult result={tested} />}
      </div>
      <ConfirmDialog
        open={removing}
        title={t('immich.settings.removeTitle')}
        message={t('immich.settings.removeConfirm')}
        confirmLabel={t('immich.settings.remove')}
        busy={remove.isPending}
        error={remove.error ? t('common.deleteFailed', { message: remove.error.message }) : null}
        onConfirm={() => remove.mutate()}
        onClose={() => setRemoving(false)}
      />
    </>
  )
}

function TestResult({ result }: { result: ImmichTestResult }) {
  const { t } = useTranslation()
  const version = result.version ? t('immich.settings.version', { version: result.version }) : ''
  if (result.ok) {
    return (
      <p className="font-medium text-green-800 dark:text-green-300">
        {t('immich.settings.testOk')} {version}
      </p>
    )
  }
  return (
    <div className="space-y-1">
      <p className="font-medium text-red-700 dark:text-red-400">
        {t('immich.settings.testMissing', { count: result.missing.length })}
      </p>
      <ul className="list-disc pl-6">
        {result.missing.map((p) => (
          <li key={p}>
            <code>{p}</code>
          </li>
        ))}
      </ul>
      {version && <p className="text-sm text-slate-700 dark:text-slate-300">{version}</p>}
    </div>
  )
}
