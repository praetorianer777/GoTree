import type { TFunction } from 'i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError, getAuthState } from '../api/client'
import { createApiToken, listApiTokens, revokeApiToken } from '../api/endpoints'
import type { ApiToken, ApiTokenRole } from '../api/types'
import { Button } from '../components/Button'
import { Choice } from '../components/Choice'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { Dialog } from '../components/Dialog'
import { Form } from '../components/Form'
import { TextField } from '../components/TextField'
import { formatDay } from '../lib/format'

/** Tokens for scripts and companion apps, created and revoked by their user. */
export function ApiTokens() {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [created, setCreated] = useState<ApiToken | null>(null)
  const [revoking, setRevoking] = useState<ApiToken | null>(null)
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const tokens = useQuery({ queryKey: ['api-tokens'], queryFn: ({ signal }) => listApiTokens(signal) })
  const revoke = useMutation({
    mutationFn: (tokenId: number) => revokeApiToken(tokenId),
    onSuccess: () => {
      setRevoking(null)
      void queryClient.invalidateQueries({ queryKey: ['api-tokens'] })
    },
  })
  const canEdit = auth.data?.tree?.role === 'owner' || auth.data?.tree?.role === 'editor'

  return (
    <section aria-labelledby={id} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {t('apiTokens.title')}
        </h2>
        <Button variant="secondary" onClick={() => setCreating(true)}>
          + {t('apiTokens.new')}
        </Button>
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('apiTokens.intro')}</p>
      <p className="text-sm text-slate-600 dark:text-slate-400">
        <a href="/api/openapi.json" className="underline">
          {t('apiTokens.docs')}
        </a>
      </p>
      {created?.token && <CreatedToken token={created} onDone={() => setCreated(null)} />}
      <p role="status" className="text-sm text-slate-600 dark:text-slate-400">
        {tokens.isPending
          ? t('app.loading')
          : tokens.isError
            ? t('common.loadFailed')
            : t('apiTokens.count', { count: tokens.data.length })}
      </p>
      {tokens.data && tokens.data.length > 0 && (
        <ul className="divide-y divide-slate-200 rounded-xl bg-surface shadow-sm border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
          {tokens.data.map((tok) => (
            <li key={tok.id} className="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
              <div className="min-w-0">
                <p className="font-medium">
                  {tok.name}
                  {tok.revokedAt && (
                    <span className="ml-2 rounded bg-slate-200 px-1.5 py-0.5 text-sm font-semibold dark:bg-slate-800">
                      {t('apiTokens.revoked')}
                    </span>
                  )}
                </p>
                <p className="text-sm text-slate-600 dark:text-slate-400">{describe(t, tok)}</p>
              </div>
              {!tok.revokedAt && (
                <Button variant="ghost" onClick={() => setRevoking(tok)}>
                  {t('apiTokens.revoke')}
                  <span className="sr-only">: {tok.name}</span>
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateTokenDialog
          canEdit={canEdit}
          onClose={() => setCreating(false)}
          onCreated={(tok) => {
            setCreating(false)
            setCreated(tok)
            void queryClient.invalidateQueries({ queryKey: ['api-tokens'] })
          }}
        />
      )}
      <ConfirmDialog
        open={revoking !== null}
        title={t('apiTokens.revokeTitle')}
        message={t('apiTokens.revokeConfirm', { name: revoking?.name ?? '' })}
        confirmLabel={t('apiTokens.revoke')}
        busy={revoke.isPending}
        error={revoke.error ? t('common.saveFailed', { message: revoke.error.message }) : null}
        onConfirm={() => revoking && revoke.mutate(revoking.id)}
        onClose={() => setRevoking(null)}
      />
    </section>
  )
}

function describe(t: TFunction, tok: ApiToken): string {
  return [
    t(`apiTokens.role_${tok.role}`),
    t('apiTokens.created', { date: formatDay(tok.createdAt) }),
    tok.lastUsedAt ? t('apiTokens.lastUsed', { date: formatDay(tok.lastUsedAt) }) : t('apiTokens.neverUsed'),
    tok.revokedAt
      ? t('apiTokens.revokedOn', { date: formatDay(tok.revokedAt) })
      : tok.expiresAt
        ? // expiresAt is the first moment it no longer works; show the last day it does.
          t('apiTokens.expires', { date: formatDay(new Date(new Date(tok.expiresAt).getTime() - 1).toISOString()) })
        : t('apiTokens.noExpiry'),
  ].join(' · ')
}

export function CreatedToken({ token, onDone }: { token: ApiToken; onDone: () => void }) {
  const { t } = useTranslation()
  const id = useId()
  const [copied, setCopied] = useState(false)
  const value = token.token!
  return (
    <section aria-labelledby={id} className="space-y-3 rounded-xl border-2 border-brand-500 p-4">
      <h3 id={id} className="text-lg font-semibold">
        {t('apiTokens.createdTitle', { name: token.name })}
      </h3>
      <p>{t('apiTokens.createdHint')}</p>
      <label htmlFor={`${id}-token`} className="sr-only">
        {t('apiTokens.tokenLabel')}
      </label>
      <input
        id={`${id}-token`}
        readOnly
        value={value}
        onFocus={(e) => e.target.select()}
        className="block min-h-control w-full rounded-lg border border-slate-500 bg-white px-3 font-mono text-sm dark:border-slate-500 dark:bg-slate-900"
      />
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => void navigator.clipboard?.writeText(value).then(() => setCopied(true))}>
          {t('apiTokens.copy')}
        </Button>
        <Button variant="secondary" onClick={onDone}>
          {t('apiTokens.done')}
        </Button>
      </div>
      <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
        {copied ? t('apiTokens.copied') : ''}
      </p>
    </section>
  )
}

function CreateTokenDialog({
  canEdit,
  onClose,
  onCreated,
}: {
  canEdit: boolean
  onClose: () => void
  onCreated: (tok: ApiToken) => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const [role, setRole] = useState<ApiTokenRole>('read')
  const [expiresOn, setExpiresOn] = useState('')
  const create = useMutation({ mutationFn: () => createApiToken({ name, role, expiresOn }), onSuccess: onCreated })
  const fields = create.error instanceof ApiError ? create.error.fields : {}
  const roles = [
    { value: 'read' as const, label: t('apiTokens.role_read'), hint: t('apiTokens.roleReadHint') },
    ...(canEdit ? [{ value: 'edit' as const, label: t('apiTokens.role_edit'), hint: t('apiTokens.roleEditHint') }] : []),
  ]
  return (
    <Dialog open onClose={onClose} title={t('apiTokens.new')}>
      <Form
        onSubmit={() => create.mutate()}
        onCancel={onClose}
        submitLabel={t('apiTokens.create')}
        busy={create.isPending}
        error={
          create.error && Object.keys(fields).length === 0
            ? t('common.saveFailed', { message: create.error.message })
            : null
        }
      >
        <TextField
          label={t('apiTokens.name')}
          hint={t('apiTokens.nameHint')}
          value={name}
          onChange={(e) => setName(e.target.value)}
          error={fields.name}
        />
        <Choice<ApiTokenRole> legend={t('apiTokens.role')} value={role} onChange={setRole} options={roles} />
        {fields.role && <p className="text-sm font-medium text-red-700 dark:text-red-400">{fields.role}</p>}
        <TextField
          type="date"
          label={t('apiTokens.expiresOn')}
          hint={t('apiTokens.expiresOnHint')}
          value={expiresOn}
          onChange={(e) => setExpiresOn(e.target.value)}
          error={fields.expiresOn}
        />
      </Form>
    </Dialog>
  )
}
