import { useTranslation } from 'react-i18next'
import { useThemeChoice, type Theme } from '../lib/theme'

export function ThemeSwitch() {
  const { t } = useTranslation()
  const [theme, setTheme] = useThemeChoice()

  return (
    <>
      <label htmlFor="theme-switch" className="sr-only">
        {t('theme.label')}
      </label>
      <select
        id="theme-switch"
        value={theme}
        onChange={(e) => setTheme(e.target.value as Theme)}
        className="min-h-11 rounded-lg border border-slate-500 bg-white px-2 text-sm dark:border-slate-500 dark:bg-slate-900"
      >
        <option value="system">{t('theme.system')}</option>
        <option value="light">{t('theme.light')}</option>
        <option value="dark">{t('theme.dark')}</option>
      </select>
    </>
  )
}
