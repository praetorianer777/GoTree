import { useTranslation } from 'react-i18next'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { Gallery } from '../media/Gallery'
import { UploadButton } from '../media/UploadButton'
import { VoiceRecorder } from '../media/VoiceRecorder'

export function MediaListPage() {
  const { t } = useTranslation()
  return (
    <Page width="gallery" className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <PageHeading title={t('nav.media')}>{t('nav.media')}</PageHeading>
        <UploadButton owner={null} />
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('media.intro')}</p>
      <details className="max-w-2xl">
        <summary className="min-h-control cursor-pointer font-medium">{t('voice.recordHere')}</summary>
        <div className="mt-2">
          <VoiceRecorder owner={null} />
        </div>
      </details>
      <Gallery owner={null} />
    </Page>
  )
}
