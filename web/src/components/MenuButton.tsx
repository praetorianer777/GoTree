import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'

const menuWidth = 256

/**
 * The lowest point a menu may reach: the bottom of the visual viewport, or
 * the top of a bar fixed to the bottom of the screen (the phone navigation,
 * marked `data-bottom-bar`), whichever is higher. The same bar is the
 * sidebar on wide screens, where it does not cover the bottom.
 */
function bottomLimit() {
  const viewport = window.visualViewport
  const bottom = viewport ? viewport.offsetTop + viewport.height : window.innerHeight
  const bar = document.querySelector('[data-bottom-bar]')?.getBoundingClientRect()
  return bar && bar.top > 0 && bar.bottom >= bottom - 1 ? Math.min(bottom, bar.top) : bottom
}

const itemsOf = (menu: HTMLElement | null) => [...(menu?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]

export interface MenuAction {
  label: string
  onSelect: () => void
  danger?: boolean
}

/**
 * A WAI-ARIA menu button for a short list of actions. The button's content
 * is what it shows; `label` is its accessible name.
 */
export function MenuButton({
  label,
  children,
  actions,
}: {
  label: string
  children: ReactNode
  actions: MenuAction[]
}) {
  const [open, setOpen] = useState(false)
  const [initial, setInitial] = useState<'first' | 'last'>('first')
  // Where the menu starts, relative to the button: right-aligned with it
  // where there is room, otherwise moved so that it stays on screen.
  const [left, setLeft] = useState(0)
  const [up, setUp] = useState(false)
  const [maxHeight, setMaxHeight] = useState<number | undefined>(undefined)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const id = useId()

  const show = (focus: 'first' | 'last') => {
    setInitial(focus)
    const rect = buttonRef.current?.getBoundingClientRect()
    if (rect) {
      const viewport = document.documentElement.clientWidth
      const width = Math.min(menuWidth, viewport - 32)
      const start = Math.max(16, Math.min(rect.right - width, viewport - 16 - width))
      setLeft(start - rect.left)
    }
    setUp(false)
    setMaxHeight(undefined)
    setOpen(true)
  }
  const close = (returnFocus: boolean) => {
    setOpen(false)
    if (returnFocus) buttonRef.current?.focus()
  }

  // Measured before paint, so a menu without room below opens upwards
  // without first flashing downwards.
  useLayoutEffect(() => {
    const menu = menuRef.current
    const button = buttonRef.current?.getBoundingClientRect()
    if (!open || !menu || !button) return
    const height = menu.offsetHeight + 8
    const below = bottomLimit() - button.bottom
    if (below >= height) return
    const above = button.top
    setUp(above > below)
    if (Math.max(above, below) < height) setMaxHeight(Math.max(above, below) - 8)
  }, [open])

  useEffect(() => {
    if (!open) return
    const list = itemsOf(menuRef.current)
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
    const list = itemsOf(menuRef.current)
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
        if (e.key.length === 1 && /\S/.test(e.key) && !e.ctrlKey && !e.metaKey && !e.altKey) {
          const key = e.key.toLowerCase()
          for (let i = 1; i <= list.length; i++) {
            const to = (at + i) % list.length
            if (list[to]?.textContent?.trim().toLowerCase().startsWith(key)) return move(to)
          }
        }
    }
  }

  if (actions.length === 0) return null
  return (
    <div ref={rootRef} className="relative">
      <button
        ref={buttonRef}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? `${id}-menu` : undefined}
        aria-label={label}
        onClick={() => (open ? close(false) : show('first'))}
        onKeyDown={onButtonKeyDown}
        className="inline-flex size-control items-center justify-center rounded-lg border border-slate-500 text-slate-800 hover:bg-slate-100 aria-expanded:bg-slate-200 dark:text-slate-100 dark:hover:bg-slate-800 dark:aria-expanded:bg-slate-800"
      >
        {children}
      </button>
      {open && (
        <div
          ref={menuRef}
          id={`${id}-menu`}
          role="menu"
          tabIndex={-1}
          aria-label={label}
          onKeyDown={onMenuKeyDown}
          style={{ left, maxHeight }}
          className={`absolute z-30 ${up ? 'bottom-full mb-1' : 'top-full mt-1'} w-64 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-xl border border-slate-300 bg-slate-50 p-2 shadow-lg shadow-slate-900/10 dark:border-slate-700 dark:bg-slate-900 dark:shadow-black/40`}
        >
          {actions.map((a) => (
            <button
              key={a.label}
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => {
                close(true)
                a.onSelect()
              }}
              className={[
                'flex min-h-control w-full items-center rounded-lg px-3 text-left hover:bg-slate-200 focus-visible:bg-slate-200 dark:hover:bg-slate-800 dark:focus-visible:bg-slate-800',
                a.danger ? 'text-red-700 dark:text-red-400' : 'text-slate-800 dark:text-slate-100',
              ].join(' ')}
            >
              {a.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
