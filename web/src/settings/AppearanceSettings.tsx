import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { ModeSwitch, PaletteSwitch } from '../components/Appearance'
import { LanguageSwitch } from '../components/Language'

/** The language, the theme and the mode, remembered in this browser. */
export function AppearanceSettings() {
  const { t } = useTranslation()
  const id = useId()
  return (
    <section aria-labelledby={id} className="space-y-4">
      <div className="border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {t('settings.appearance')}
        </h2>
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('settings.appearanceIntro')}</p>
      <LanguageSwitch className="max-w-md" />
      <PaletteSwitch />
      <ModeSwitch showLegend className="max-w-md" />
    </section>
  )
}
