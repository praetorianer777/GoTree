import { useTranslation } from 'react-i18next'
import { PageHeading } from '../components/PageHeading'
import { ImmichSettings } from '../immich/ImmichSettings'
import { ApiTokens } from '../settings/ApiTokens'
import { AppearanceSettings } from '../settings/AppearanceSettings'

export function SettingsPage() {
  const { t } = useTranslation()
  return (
    <div className="max-w-3xl space-y-10">
      <PageHeading title={t('settings.title')}>{t('settings.title')}</PageHeading>
      <AppearanceSettings />
      <ImmichSettings />
      <ApiTokens />
    </div>
  )
}
