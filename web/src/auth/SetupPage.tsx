import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError, getAuthState, setup } from '../api/client'
import { Button } from '../components/Button'
import { TextField } from '../components/TextField'
import { clearUserData } from '../lib/queryClient'
import { AuthCard } from './AuthCard'
import { FormError } from './FormError'

export function SetupPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [treeName, setTreeName] = useState('')
  const [setupCode, setSetupCode] = useState('')
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const codeRequired = auth.data?.setupCodeRequired ?? false
  const [mismatch, setMismatch] = useState(false)

  const mutation = useMutation({
    mutationFn: setup,
    onSuccess: (state) => {
      clearUserData(queryClient)
      queryClient.setQueryData(['auth'], state)
    },
  })
  const fields = mutation.error instanceof ApiError ? mutation.error.fields : {}
  const codeWrong = mutation.error instanceof ApiError && mutation.error.code === 'setup_code'
  let formError: string | null = null
  if (mutation.error instanceof ApiError && mutation.error.status === 429) formError = t('auth.throttled')
  else if (mutation.error && !codeWrong && Object.keys(fields).length === 0)
    formError = t('auth.setupFailed', { message: mutation.error.message })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) {
      setMismatch(true)
      return
    }
    setMismatch(false)
    mutation.mutate({ username, password, treeName, ...(codeRequired ? { setupCode } : {}) })
  }

  return (
    <AuthCard title={t('auth.setupTitle')} intro={t('auth.setupIntro')}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={formError} />
        {codeRequired && (
          <TextField
            label={t('auth.setupCode')}
            hint={t('auth.setupCodeHint')}
            autoComplete="off"
            spellCheck={false}
            required
            value={setupCode}
            onChange={(e) => setSetupCode(e.target.value)}
            error={codeWrong ? t('auth.setupCodeWrong') : undefined}
          />
        )}
        <TextField
          label={t('auth.treeName')}
          hint={t('auth.treeNameHint')}
          value={treeName}
          onChange={(e) => setTreeName(e.target.value)}
          placeholder={t('auth.treeNamePlaceholder')}
          error={fields.treeName}
        />
        <TextField
          label={t('auth.username')}
          autoComplete="username"
          required
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={fields.username}
        />
        <TextField
          label={t('auth.password')}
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
          {t('auth.createAccount')}
        </Button>
      </form>
    </AuthCard>
  )
}
