import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { languages, type LanguageChoice } from '../i18n'
import { languageChoices, useLanguageChoice } from '../lib/language'
import { GlobeIcon } from './icons'

/** Each language is named in itself, so it can be found from any other. */
export function LanguageName({ choice }: { choice: LanguageChoice }) {
  const { t } = useTranslation()
  return <span lang={choice === 'system' ? undefined : choice}>{t(`language.${choice}`)}</span>
}

const segment =
  'flex min-h-control flex-1 cursor-pointer items-center justify-center gap-2 rounded-md px-3 text-sm whitespace-nowrap break-normal font-medium text-slate-700 hover:bg-slate-100 has-[:checked]:bg-brand-700 has-[:checked]:text-white has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-[var(--gt-focus)] has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-solid dark:text-slate-200 dark:hover:bg-slate-800'

/** System, English or Deutsch as a row of radio buttons, for Settings → Appearance. */
export function LanguageSwitch({ className = '' }: { className?: string }) {
  const { t } = useTranslation()
  const [choice, setChoice] = useLanguageChoice()
  const name = useId()
  return (
    <fieldset className={className}>
      <legend className="mb-2 font-semibold">{t('language.label')}</legend>
      <div className="flex flex-wrap gap-1 rounded-lg border border-slate-300 bg-surface p-1 dark:border-slate-700">
        {languageChoices.map((value) => (
          <label key={value} className={segment}>
            <input
              type="radio"
              name={name}
              value={value}
              className="sr-only"
              checked={choice === value}
              onChange={() => setChoice(value)}
            />
            <LanguageName choice={value} />
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/**
 * A small English · Deutsch toggle for pages without the settings, such as
 * sign-in and the share view. It shows the language in use, which may come
 * from the browser, and choosing one remembers it.
 */
export function LanguageLinks({ className = '', buttonClassName = '' }: { className?: string; buttonClassName?: string }) {
  const { t, i18n } = useTranslation()
  const [, setChoice] = useLanguageChoice()
  return (
    <div role="group" aria-label={t('language.label')} className={`flex items-center gap-1 ${className}`}>
      <GlobeIcon className="size-5 shrink-0" />
      {languages.map((lng) => (
        <button
          key={lng}
          type="button"
          aria-pressed={i18n.language === lng}
          onClick={() => setChoice(lng)}
          className={`inline-flex min-h-control items-center rounded-md px-2 text-sm font-medium underline-offset-4 aria-pressed:font-semibold aria-pressed:underline ${buttonClassName}`}
        >
          <LanguageName choice={lng} />
        </button>
      ))}
    </div>
  )
}
