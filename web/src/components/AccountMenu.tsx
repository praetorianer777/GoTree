import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { languageChoices, useLanguageChoice } from '../lib/language'
import { useThemeChoice } from '../lib/theme'
import { LanguageName } from './Language'
import { modes } from './modes'
import { ChevronDownIcon, LogOutIcon, SettingsIcon } from './icons'

const item =
  'flex min-h-control w-full items-center gap-3 rounded-lg px-3 text-left text-slate-800 hover:bg-slate-200 focus-visible:bg-slate-200 dark:text-slate-100 dark:hover:bg-slate-800 dark:focus-visible:bg-slate-800'

const menuItems = (menu: HTMLElement | null) => [
  ...(menu?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? []),
]

interface Props {
  name: string
  onLogOut: () => void
}

/**
 * The account controls in the header, as a WAI-ARIA menu button: who is
 * signed in, the theme, the language, the settings and logging out. Items are found by
 * their role, so a new entry only needs `role="menuitem"` and `tabIndex={-1}`.
 */
export function AccountMenu({ name, onLogOut }: Props) {
  const { t } = useTranslation()
  const [theme, setTheme] = useThemeChoice()
  const [language, setLanguage] = useLanguageChoice()
  const [open, setOpen] = useState(false)
  // Which item takes focus once the menu has rendered: the first or the last.
  const [initial, setInitial] = useState<'first' | 'last'>('first')
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const id = useId()

  const show = (focus: 'first' | 'last') => {
    setInitial(focus)
    setOpen(true)
  }

  const close = (returnFocus: boolean) => {
    setOpen(false)
    if (returnFocus) buttonRef.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    const list = menuItems(menuRef.current)
    ;(initial === 'first' ? list[0] : list[list.length - 1])?.focus()
    const onPointerDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [open, initial])

  const onButtonKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      show(e.key === 'ArrowDown' ? 'first' : 'last')
    }
  }

  const onMenuKeyDown = (e: KeyboardEvent) => {
    const list = menuItems(menuRef.current)
    const at = list.indexOf(document.activeElement as HTMLElement)
    const move = (to: number) => {
      e.preventDefault()
      list[(to + list.length) % list.length]?.focus()
    }
    switch (e.key) {
      case 'ArrowDown':
        return move(at + 1)
      case 'ArrowUp':
        return move(at - 1)
      case 'Home':
        return move(0)
      case 'End':
        return move(list.length - 1)
      case 'Escape':
        e.preventDefault()
        return close(true)
      case 'Tab':
        return close(false)
      default:
        // Type-ahead: the next item whose label starts with the typed letter.
        if (e.key.length === 1 && /\S/.test(e.key) && !e.ctrlKey && !e.metaKey && !e.altKey) {
          const key = e.key.toLowerCase()
          for (let i = 1; i <= list.length; i++) {
            const to = (at + i) % list.length
            if (list[to]?.textContent?.trim().toLowerCase().startsWith(key)) return move(to)
          }
        }
    }
  }

  const initialLetter = name.trim().charAt(0).toUpperCase() || '?'

  return (
    <div ref={rootRef} className="relative">
      <button
        ref={buttonRef}
        type="button"
        id={`${id}-button`}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? `${id}-menu` : undefined}
        onClick={() => (open ? close(false) : show('first'))}
        onKeyDown={onButtonKeyDown}
        className="flex min-h-control items-center gap-2 rounded-full py-1 pr-2 pl-1 text-slate-800 hover:bg-slate-200 aria-expanded:bg-slate-200 dark:text-slate-100 dark:hover:bg-slate-800 dark:aria-expanded:bg-slate-800"
      >
        <span
          aria-hidden="true"
          className="flex size-8 items-center justify-center rounded-full bg-brand-700 font-semibold text-white dark:bg-brand-100 dark:text-brand-800"
        >
          {initialLetter}
        </span>
        <span className="sr-only font-medium sm:not-sr-only sm:inline-block sm:max-w-40 sm:truncate">{name}</span>
        <span className="sr-only">{t('account.menuSuffix')}</span>
        <ChevronDownIcon />
      </button>

      {open && (
        <div className="absolute top-full right-0 z-40 mt-2 w-64 max-w-[calc(100vw-2rem)] rounded-xl border border-slate-300 bg-slate-50 p-2 shadow-lg shadow-slate-900/10 dark:border-slate-700 dark:bg-slate-900 dark:shadow-black/40">
          <p id={`${id}-who`} className="px-3 pt-2 pb-3 text-sm text-slate-600 dark:text-slate-400">
            {t('account.signedIn')}{' '}
            <span className="block truncate text-base font-semibold text-slate-900 dark:text-white">{name}</span>
          </p>
          <div
            ref={menuRef}
            id={`${id}-menu`}
            role="menu"
            tabIndex={-1}
            aria-labelledby={`${id}-who`}
            onKeyDown={onMenuKeyDown}
            className="border-t border-slate-200 pt-2 dark:border-slate-700"
          >
            <fieldset>
              <legend className="px-3 pb-1 text-sm font-semibold text-slate-600 dark:text-slate-400">
                {t('theme.mode')}
              </legend>
              {modes.map(({ value, Icon }) => (
                <button
                  key={value}
                  type="button"
                  role="menuitemradio"
                  aria-checked={theme === value}
                  tabIndex={-1}
                  onClick={() => {
                    setTheme(value)
                    close(true)
                  }}
                  className={`${item} aria-checked:font-semibold`}
                >
                  <Icon />
                  <span className="flex-1">{t(`theme.${value}`)}</span>
                  {theme === value && <span aria-hidden="true">✓</span>}
                </button>
              ))}
            </fieldset>
            <hr className="my-2 border-slate-200 dark:border-slate-700" />
            <fieldset>
              <legend className="px-3 pb-1 text-sm font-semibold text-slate-600 dark:text-slate-400">
                {t('account.language')}
              </legend>
              {languageChoices.map((value) => (
                <button
                  key={value}
                  type="button"
                  role="menuitemradio"
                  aria-checked={language === value}
                  tabIndex={-1}
                  onClick={() => {
                    setLanguage(value)
                    close(true)
                  }}
                  className={`${item} aria-checked:font-semibold`}
                >
                  <span className="flex-1">
                    <LanguageName choice={value} />
                  </span>
                  {language === value && <span aria-hidden="true">✓</span>}
                </button>
              ))}
            </fieldset>
            <hr className="my-2 border-slate-200 dark:border-slate-700" />
            <Link to="/settings" role="menuitem" tabIndex={-1} onClick={() => close(false)} className={item}>
              <SettingsIcon />
              {t('account.settings')}
            </Link>
            <button
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => {
                close(true)
                onLogOut()
              }}
              className={item}
            >
              <LogOutIcon />
              {t('app.logOut')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
