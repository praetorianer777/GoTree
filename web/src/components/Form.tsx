import { useEffect, useRef, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { FormError } from '../auth/FormError'
import { Button } from './Button'

interface Props {
  onSubmit: () => void
  onCancel: () => void
  submitLabel: string
  busy?: boolean
  error?: string | null
  children: ReactNode
  /** Extra actions on the left, e.g. Delete. */
  secondary?: ReactNode
}

/**
 * A dialog form: Ctrl/Cmd+Enter submits from any field. Nothing submits
 * while `busy`, so a held or repeated shortcut cannot save twice.
 */
export function Form({ onSubmit, onCancel, submitLabel, busy, error, children, secondary }: Props) {
  const { t } = useTranslation()
  // Set on submit, cleared once a failure has taken the focus or the user types on.
  const attempted = useRef(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    attempted.current = true
    onSubmit()
  }
  const ref = useRef<HTMLFormElement>(null)
  useEffect(() => {
    const form = ref.current
    if (!form) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
        e.preventDefault()
        if (!e.repeat) form.requestSubmit()
      }
    }
    form.addEventListener('keydown', onKeyDown)
    return () => form.removeEventListener('keydown', onKeyDown)
  }, [])
  // A failed save leaves the user where they pressed Save, with errors
  // scattered over a long dialog: focus goes to the first marked field, which
  // reads out its error, or else to the message above the form.
  const errorRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const form = ref.current
    if (!attempted.current || busy || !form) return
    const target = form.querySelector<HTMLElement>('[aria-invalid="true"]') ?? (error ? errorRef.current : null)
    if (!target) return
    attempted.current = false
    target.focus()
  })
  return (
    <form
      ref={ref}
      onSubmit={submit}
      onInput={() => {
        attempted.current = false
      }}
      noValidate
      className="space-y-4"
    >
      <FormError ref={errorRef} message={error ?? null} />
      {children}
      <div className="flex flex-col-reverse gap-2 pt-2 sm:flex-row sm:items-center sm:justify-between">
        <div>{secondary}</div>
        <div className="flex flex-col-reverse gap-2 sm:flex-row">
          <Button type="button" variant="secondary" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" busy={busy}>
            {submitLabel}
            <span className="sr-only"> ({t('shortcuts.ctrlEnter')})</span>
          </Button>
        </div>
      </div>
    </form>
  )
}
