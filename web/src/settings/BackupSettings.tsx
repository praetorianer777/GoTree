import { useId } from 'react'
import { useTranslation } from 'react-i18next'

/** The download of the whole instance, for administrators. */
export function BackupSettings() {
  const { t } = useTranslation()
  const id = useId()
  return (
    <section aria-labelledby={id} className="space-y-3">
      <h2 id={id} className="border-b border-slate-200 pb-2 text-xl font-semibold dark:border-slate-800">
        {t('backup.title')}
      </h2>
      <p className="text-slate-700 dark:text-slate-300">{t('backup.intro')}</p>
      <a
        href="/api/backup"
        download
        className="inline-flex min-h-control items-center rounded-lg bg-brand-700 px-4 font-medium text-white hover:bg-brand-800"
      >
        {t('backup.download')}
      </a>
    </section>
  )
}
