import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { changePassword, getAccount, revokeOwnTokens, signOutOtherSessions, updateAccount } from '../api/endpoints'
import { FormError } from '../auth/FormError'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { TextField } from '../components/TextField'

const card = 'space-y-4 rounded-xl border border-slate-200 bg-surface p-4 shadow-sm dark:border-slate-800'

/** The signed-in user's own account: display name, password, sessions and API tokens. */
export function AccountSettings() {
  const { t } = useTranslation()
  const id = useId()
  const account = useQuery({ queryKey: ['account'], queryFn: ({ signal }) => getAccount(signal) })
  return (
    <section aria-labelledby={id} className="space-y-4">
      <h2 id={id} className="border-b border-slate-200 pb-2 text-xl font-semibold dark:border-slate-800">
        {t('myAccount.title')}
      </h2>
      {account.isPending ? (
        <p role="status">{t('app.loading')}</p>
      ) : account.isError ? (
        <p role="alert">{t('common.loadFailed')}</p>
      ) : (
        <>
          <p className="text-slate-700 dark:text-slate-300">
            {t('myAccount.signedInAs', { username: account.data.username })}
          </p>
          <DisplayNameForm initial={account.data.displayName} />
          <PasswordForm username={account.data.username} activeTokens={account.data.activeTokens} />
          <Sessions others={account.data.otherSessions} />
          <Tokens active={account.data.activeTokens} />
        </>
      )}
    </section>
  )
}

function DisplayNameForm({ initial }: { initial: string }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [name, setName] = useState(initial)
  const save = useMutation({
    mutationFn: () => updateAccount(name),
    onSuccess: (acc) => {
      queryClient.setQueryData(['account'], acc)
      void queryClient.invalidateQueries({ queryKey: ['auth'] })
    },
  })
  const fields = save.error instanceof ApiError ? save.error.fields : {}
  const submit = (e: FormEvent) => {
    e.preventDefault()
    save.mutate()
  }
  return (
    <form onSubmit={submit} noValidate className={card}>
      <TextField
        label={t('myAccount.displayName')}
        hint={t('myAccount.displayNameHint')}
        autoComplete="name"
        value={name}
        onChange={(e) => {
          setName(e.target.value)
          save.reset()
        }}
        error={fields.displayName}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="secondary" busy={save.isPending}>
          {t('myAccount.saveName')}
        </Button>
        <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
          {save.isSuccess ? t('myAccount.saved') : ''}
        </p>
      </div>
      {save.error && Object.keys(fields).length === 0 && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: save.error.message })}
        </p>
      )}
    </form>
  )
}

function PasswordForm({ username, activeTokens }: { username: string; activeTokens: number }) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const change = useMutation({
    mutationFn: () => changePassword(current, password),
    onSuccess: () => {
      setCurrent('')
      setPassword('')
      setConfirm('')
      void queryClient.invalidateQueries({ queryKey: ['account'] })
    },
  })
  const fields = change.error instanceof ApiError ? change.error.fields : {}
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) {
      setMismatch(true)
      return
    }
    setMismatch(false)
    change.mutate()
  }
  return (
    <form onSubmit={submit} noValidate aria-labelledby={id} className={card}>
      <h3 id={id} className="text-lg font-semibold">
        {t('myAccount.changePassword')}
      </h3>
      <p className="text-sm text-slate-600 dark:text-slate-400">{t('myAccount.changePasswordHint')}</p>
      <FormError
        message={
          change.error && Object.keys(fields).length === 0
            ? t('common.saveFailed', { message: change.error.message })
            : null
        }
      />
      <input type="text" autoComplete="username" value={username} readOnly hidden />
      <TextField
        label={t('myAccount.currentPassword')}
        type="password"
        autoComplete="current-password"
        value={current}
        onChange={(e) => setCurrent(e.target.value)}
        error={fields.currentPassword}
      />
      <TextField
        label={t('myAccount.newPassword')}
        hint={t('auth.passwordHint')}
        type="password"
        autoComplete="new-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        error={fields.newPassword}
      />
      <TextField
        label={t('auth.confirmPassword')}
        type="password"
        autoComplete="new-password"
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
        error={mismatch ? t('auth.passwordMismatch') : undefined}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="secondary" busy={change.isPending}>
          {t('myAccount.changePassword')}
        </Button>
        <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
          {change.isSuccess
            ? activeTokens > 0
              ? t('myAccount.passwordChangedTokens')
              : t('myAccount.passwordChanged')
            : ''}
        </p>
      </div>
    </form>
  )
}

function Sessions({ others }: { others: number }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const signOut = useMutation({
    mutationFn: signOutOtherSessions,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['account'] }),
  })
  return (
    <div className={card}>
      <p>{t('myAccount.otherSessions', { count: others })}</p>
      {others > 0 && (
        <Button variant="secondary" busy={signOut.isPending} onClick={() => signOut.mutate()}>
          {t('myAccount.signOutOthers')}
        </Button>
      )}
      <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
        {signOut.isSuccess ? t('myAccount.signedOut', { count: signOut.data.signedOut }) : ''}
      </p>
      {signOut.error && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: signOut.error.message })}
        </p>
      )}
    </div>
  )
}

/** Changing the password keeps API tokens working; this revokes them all. */
function Tokens({ active }: { active: number }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [confirming, setConfirming] = useState(false)
  const revoke = useMutation({
    mutationFn: revokeOwnTokens,
    onSuccess: () => {
      setConfirming(false)
      void queryClient.invalidateQueries({ queryKey: ['account'] })
      void queryClient.invalidateQueries({ queryKey: ['api-tokens'] })
    },
  })
  return (
    <div className={card}>
      <p>{t('myAccount.activeTokens', { count: active })}</p>
      {active > 0 && (
        <Button variant="secondary" onClick={() => setConfirming(true)}>
          {t('myAccount.revokeTokens')}
        </Button>
      )}
      <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
        {revoke.isSuccess ? t('myAccount.revokedTokens', { count: revoke.data.revoked }) : ''}
      </p>
      <ConfirmDialog
        open={confirming}
        title={t('myAccount.revokeTokensTitle')}
        message={t('myAccount.revokeTokensConfirm')}
        confirmLabel={t('myAccount.revokeTokens')}
        busy={revoke.isPending}
        error={revoke.error ? t('common.saveFailed', { message: revoke.error.message }) : null}
        onConfirm={() => revoke.mutate()}
        onClose={() => setConfirming(false)}
      />
    </div>
  )
}
