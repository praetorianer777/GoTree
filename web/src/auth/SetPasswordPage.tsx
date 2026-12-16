import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { getAccountLink, redeemAccountLink } from '../api/endpoints'
import { Button } from '../components/Button'
import { TextField } from '../components/TextField'
import { clearUserData } from '../lib/queryClient'
import { AuthCard } from './AuthCard'
import { FormError } from './FormError'

/**
 * Where an invitation or reset link leads: the user chooses a password and
 * is signed in. Visitors have no session yet, so this sits outside the gate.
 */
export function SetPasswordPage() {
  const { t } = useTranslation()
  const { token = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const info = useQuery({ queryKey: ['account-link', token], queryFn: ({ signal }) => getAccountLink(token, signal) })
  const mutation = useMutation({
    mutationFn: () => redeemAccountLink(token, password),
    onSuccess: (state) => {
      clearUserData(queryClient)
      queryClient.setQueryData(['auth'], state)
      void navigate('/', { replace: true })
    },
  })
  const fields = mutation.error instanceof ApiError ? mutation.error.fields : {}
  const formError =
    mutation.error && Object.keys(fields).length === 0 ? t('setPassword.failed', { message: mutation.error.message }) : null

  if (info.isPending) {
    return (
      <p role="status" className="p-6 text-slate-700 dark:text-slate-300">
        {t('app.loading')}
      </p>
    )
  }
  if (info.isError) {
    const gone = info.error instanceof ApiError && info.error.status === 404
    return (
      <AuthCard title={t('setPassword.invalidTitle')}>
        <p role="alert" className="text-slate-700 dark:text-slate-300">
          {gone ? t('setPassword.invalid') : t('common.loadFailed')}
        </p>
        <Link to="/" className="mt-4 inline-flex min-h-control items-center font-medium underline">
          {t('setPassword.toLogin')}
        </Link>
      </AuthCard>
    )
  }

  const invite = info.data.purpose === 'invite'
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
    <AuthCard
      title={invite ? t('setPassword.inviteTitle') : t('setPassword.resetTitle')}
      intro={invite ? t('setPassword.inviteIntro') : t('setPassword.resetIntro')}
    >
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={formError} />
        <TextField label={t('auth.username')} autoComplete="username" readOnly value={info.data.username} />
        <TextField
          label={t('setPassword.password')}
          hint={t('auth.passwordHint')}
          type="password"
          autoComplete="new-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={fields.password}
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
          {t('setPassword.submit')}
        </Button>
      </form>
    </AuthCard>
  )
}
