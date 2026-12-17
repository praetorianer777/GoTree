import { useEffect, useId, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import { applyUpdate, checkForUpdate, onUpdateReady, updateReady } from '../lib/swUpdate'
import { Button } from './Button'

const isSearch = (el: EventTarget | null) =>
  el instanceof HTMLElement && (el.matches('input[type=search]') || !!el.closest('search, [role=search]'))

/**
 * Offers a reload once a new version of GoTree is installed. It stays until
 * acted on; "Later" shrinks it to a small button. Layout places it at the
 * top of the page content, in the flow, so it pushes the page down instead
 * of covering its heading. Reloading only ever happens on request, and asks
 * again while the page holds typed input that has not been sent.
 */
export function UpdateNotice() {
  const { t } = useTranslation()
  const ready = useSyncExternalStore(onUpdateReady, updateReady)
  const { pathname } = useLocation()
  const [later, setLater] = useState(false)
  const [confirming, setConfirming] = useState(false)
  // A ref, not state: a state update in this capture listener runs before
  // React sees the input event, flushes any pending render of the form with
  // its old value, and so resets the field the user is typing into (#172).
  const dirty = useRef(false)
  const titleId = useId()

  // Leaving a page leaves its input behind anyway.
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs on every navigation
  useEffect(() => {
    dirty.current = false
    checkForUpdate()
  }, [pathname])

  useEffect(() => {
    const onInput = (e: Event) => {
      if (!isSearch(e.target)) dirty.current = true
    }
    const onSubmit = () => {
      dirty.current = false
    }
    document.addEventListener('input', onInput, true)
    document.addEventListener('submit', onSubmit, true)
    return () => {
      document.removeEventListener('input', onInput, true)
      document.removeEventListener('submit', onSubmit, true)
    }
  }, [])

  const reload = () => {
    if (dirty.current && !confirming) setConfirming(true)
    else applyUpdate()
  }

  let body = null
  if (ready && later) {
    body = (
      <button
        type="button"
        onClick={() => setLater(false)}
        className="fixed right-4 bottom-24 z-40 flex min-h-control items-center gap-2 rounded-full bg-brand-700 px-4 font-medium text-white shadow-lg hover:bg-brand-800 md:bottom-6 print:hidden"
      >
        <span aria-hidden="true">↻</span>
        {t('app.updateAvailable')}
      </button>
    )
  } else if (ready) {
    body = (
      <section
        aria-labelledby={titleId}
        className="mb-6 max-w-2xl rounded-xl border-2 border-brand-700 bg-surface p-4 text-slate-900 shadow-sm dark:border-brand-100 dark:text-slate-100 print:hidden"
      >
        <h2 id={titleId} className="font-semibold">
          <span aria-hidden="true">↻ </span>
          {t('app.updateReady')}
        </h2>
        <p className="mt-1 text-sm text-slate-700 dark:text-slate-300">
          {confirming ? t('app.updateUnsaved') : t('app.updateHint')}
        </p>
        <div className="mt-3 flex flex-wrap gap-2">
          <Button onClick={reload}>{confirming ? t('app.reloadAnyway') : t('app.reload')}</Button>
          <Button
            variant="secondary"
            onClick={() => {
              setConfirming(false)
              setLater(true)
            }}
          >
            {t('app.later')}
          </Button>
        </div>
      </section>
    )
  }

  // The live region is always in the page, so the notice is announced when it appears.
  return <div role="status">{body}</div>
}
