import { useEffect, useId, useRef, type ComponentType, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink } from 'react-router'
import type { ParseKeys } from 'i18next'

export interface NavSheetItem {
  to: string
  key: ParseKeys
  Icon: ComponentType
  end: boolean
}

interface Props {
  open: boolean
  onClose: () => void
  items: readonly NavSheetItem[]
  /** Gets focus back when the sheet closes; the tab that opened it. */
  returnFocus: RefObject<HTMLElement | null>
}

/**
 * The phone navigation's More sheet: the pages the bottom bar has no room
 * for, in a native modal <dialog> that slides up from the bar. The browser
 * provides the focus trap and the inert background.
 */
export function NavSheet({ open, onClose, items, returnFocus }: Props) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()

  useEffect(() => {
    const el = ref.current
    if (!el) return
    if (open && !el.open) el.showModal()
    if (!open && el.open) {
      el.close()
      // Browsers restore focus on close themselves, but not all of them, and
      // jsdom not at all. On navigation the layout moves focus on to the new
      // page's heading afterwards, as its effect runs after this one.
      returnFocus.current?.focus()
    }
  }, [open, returnFocus])

  return (
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- the handlers only close it: Escape for the keyboard, a tap on the backdrop for touch
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onKeyDown={(e) => {
        if (e.key !== 'Escape') return
        e.preventDefault()
        onClose()
      }}
      // A click on the dialog itself, not its content, is a tap on the backdrop.
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
      className="gt-on-sidebar m-0 mt-auto max-h-[85dvh] w-full max-w-none rounded-t-2xl border-t border-sidebar-line bg-sidebar p-0 text-sidebar-ink shadow-xl backdrop:bg-slate-950/50 motion-safe:open:animate-[gt-sheet-in_200ms_ease-out]"
    >
      {open && (
        <div className="flex max-h-[85dvh] flex-col pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)]">
          <div className="flex items-center justify-between gap-4 border-b border-sidebar-line py-2 pr-2 pl-5">
            <h2 id={titleId} className="text-lg font-semibold">
              {t('nav.moreTitle')}
            </h2>
            <button
              type="button"
              onClick={onClose}
              className="inline-flex size-11 items-center justify-center rounded-lg text-sidebar-muted hover:bg-sidebar-hover hover:text-sidebar-ink"
            >
              <span aria-hidden="true" className="text-2xl leading-none">
                ×
              </span>
              <span className="sr-only">{t('common.close')}</span>
            </button>
          </div>
          <ul className="flex flex-col gap-0.5 overflow-y-auto px-3 pt-2 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
            {items.map(({ to, key, Icon, end }) => (
              <li key={to}>
                <NavLink
                  to={to}
                  end={end}
                  onClick={onClose}
                  className={({ isActive }) =>
                    [
                      'relative flex min-h-12 items-center gap-3 rounded-lg px-3 py-2 font-medium',
                      isActive
                        ? 'bg-sidebar-active text-sidebar-active-ink before:absolute before:inset-y-2 before:left-0 before:w-0.5 before:rounded-full before:bg-sidebar-mark'
                        : 'text-sidebar-muted hover:bg-sidebar-hover hover:text-sidebar-ink',
                    ].join(' ')
                  }
                >
                  <Icon />
                  {t(key)}
                </NavLink>
              </li>
            ))}
          </ul>
        </div>
      )}
    </dialog>
  )
}
