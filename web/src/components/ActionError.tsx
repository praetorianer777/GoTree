import { useTranslation } from 'react-i18next'

/**
 * The failure of a button action that has no form to show it in, announced
 * when it appears. Pass the errors of the mutations it stands for.
 */
export function ActionError({ errors, className }: { errors: (Error | null)[]; className?: string }) {
  const { t } = useTranslation()
  const error = errors.find((e) => e !== null)
  if (!error) return null
  return (
    <p role="alert" className={['text-sm font-medium text-red-700 dark:text-red-400', className ?? ''].join(' ')}>
      {t('common.actionFailed', { message: error.message })}
    </p>
  )
}
