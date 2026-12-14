import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError, logout } from '../api/client'
import { changePassword } from '../api/endpoints'
import { Button } from '../components/Button'
import { TextField } from '../components/TextField'
import { AuthCard } from './AuthCard'
import { FormError } from './FormError'

/** Asks for a new password after signing in with one an administrator chose. */
export function ChangePasswordPage({ username }: { username: string }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const mutation = useMutation({
    mutationFn: () => changePassword(current, password),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['auth'] }),
  })
  const signOut = useMutation({ mutationFn: logout, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['auth'] }) })
  const fields = mutation.error instanceof ApiError ? mutation.error.fields : {}
  const formError =
    mutation.error && Object.keys(fields).length === 0 ? t('common.saveFailed', { message: mutation.error.message }) : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) {
      setMismatch(true)
      return
    }
    setMismatch(false)
    mutation.mutate()
  }
  return (
    <AuthCard title={t('setPassword.changeTitle')} intro={t('setPassword.changeIntro')}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={formError} />
        <TextField label={t('auth.username')} autoComplete="username" readOnly value={username} />
        <TextField
          label={t('myAccount.currentPassword')}
          type="password"
          autoComplete="current-password"
          required
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          error={fields.currentPassword}
        />
        <TextField
          label={t('myAccount.newPassword')}
          hint={t('auth.passwordHint')}
          type="password"
          autoComplete="new-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={fields.newPassword}
        />
        <TextField
          label={t('auth.confirmPassword')}
          type="password"
          autoComplete="new-password"
          required
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          error={mismatch ? t('auth.passwordMismatch') : undefined}
        />
        <Button type="submit" busy={mutation.isPending} className="w-full">
          {t('myAccount.changePassword')}
        </Button>
        <Button type="button" variant="ghost" className="w-full" busy={signOut.isPending} onClick={() => signOut.mutate()}>
          {t('app.logOut')}
        </Button>
      </form>
    </AuthCard>
  )
}
