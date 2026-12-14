import { registerSW } from 'virtual:pwa-register'

// Browsers look for a new service worker only on full page loads, which a
// single-page app rarely does; these checks find a new build without one.
const PERIOD_MS = 60 * 60 * 1000
const MIN_GAP_MS = 60 * 1000

let ready = false
let registration: ServiceWorkerRegistration | undefined
let apply: ((reload?: boolean) => Promise<void>) | undefined
let lastCheck = 0
const listeners = new Set<() => void>()

/**
 * Registers the service worker. A new version is only announced: reloading
 * is left to the user, so nothing they are typing is thrown away.
 */
export function startServiceWorker() {
  apply = registerSW({
    immediate: true,
    onNeedRefresh: () => {
      ready = true
      for (const l of listeners) l()
    },
    onRegisteredSW: (_url, reg) => {
      registration = reg
      if (reg) setInterval(() => checkForUpdate(true), PERIOD_MS)
    },
  })
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') checkForUpdate()
  })
  window.addEventListener('online', () => checkForUpdate())
}

/** Asks the server for a new build, at most once a minute unless forced. */
export function checkForUpdate(force = false) {
  const reg = registration
  if (!reg || reg.installing || ready || !navigator.onLine) return
  const now = Date.now()
  if (!force && now - lastCheck < MIN_GAP_MS) return
  lastCheck = now
  // A failed check (offline, server restarting) is simply retried next time.
  reg.update().catch(() => undefined)
}

export const updateReady = () => ready

export function onUpdateReady(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

/** Activates the waiting version and reloads the page. */
export function applyUpdate() {
  if (!registration) {
    void apply?.(true)
    return
  }
  const waiting = registration.waiting
  // A page the old version never controlled lets the new one take over at
  // once, so there is nothing left to wait for.
  if (!waiting) {
    window.location.reload()
    return
  }
  // A build found by checkForUpdate counts as "external" to workbox-window,
  // which then skips its own reload, so the page reloads here once the new
  // version has taken over.
  navigator.serviceWorker.addEventListener('controllerchange', () => window.location.reload(), { once: true })
  waiting.postMessage({ type: 'SKIP_WAITING' })
}
