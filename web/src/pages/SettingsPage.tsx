import { useTranslation } from 'react-i18next'
import { PageHeading } from '../components/PageHeading'
import { ApiTokens } from '../settings/ApiTokens'

export function SettingsPage() {
  const { t } = useTranslation()
  return (
    <div className="max-w-3xl space-y-6">
      <PageHeading title={t('settings.title')}>{t('settings.title')}</PageHeading>
      <ApiTokens />
    </div>
  )
}
