import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'

export type Theme = 'system' | 'light' | 'dark'

const key = 'gotree-theme'
const darkQuery = '(prefers-color-scheme: dark)'

export function storedTheme(): Theme {
  try {
    const v = localStorage.getItem(key)
    return v === 'light' || v === 'dark' ? v : 'system'
  } catch {
    return 'system'
  }
}

/** Applies the theme to <html>, the same way public/theme.js does at load. */
export function applyTheme(theme: Theme) {
  const dark = theme === 'dark' || (theme === 'system' && window.matchMedia?.(darkQuery).matches)
  document.documentElement.classList.toggle('dark', !!dark)
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#0f1510' : '#2f5e29')
}

export function saveTheme(theme: Theme) {
  try {
    if (theme === 'system') localStorage.removeItem(key)
    else localStorage.setItem(key, theme)
  } catch {
    // Without storage the choice lasts until the page is reloaded.
  }
  applyTheme(theme)
}

/** Follows system changes while the theme is "system"; returns the unsubscribe. */
export function watchSystemTheme(getTheme: () => Theme): () => void {
  const mq = window.matchMedia?.(darkQuery)
  if (!mq) return () => {}
  const onChange = () => {
    if (getTheme() === 'system') applyTheme('system')
  }
  mq.addEventListener('change', onChange)
  return () => mq.removeEventListener('change', onChange)
}

function subscribeDark(onChange: () => void): () => void {
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  return () => observer.disconnect()
}

/** Whether the app is dark right now, which may differ from the system setting. */
export function useDark(): boolean {
  return useSyncExternalStore(subscribeDark, () => document.documentElement.classList.contains('dark'))
}

/**
 * The stored theme choice and a setter that saves and applies it. While the
 * choice is "system", the app follows changes to the system setting.
 */
export function useThemeChoice(): [Theme, (next: Theme) => void] {
  const [theme, setTheme] = useState<Theme>(storedTheme)
  const current = useRef(theme)
  useEffect(() => {
    current.current = theme
  }, [theme])
  useEffect(() => watchSystemTheme(() => current.current), [])
  const choose = useCallback((next: Theme) => {
    setTheme(next)
    saveTheme(next)
  }, [])
  return [theme, choose]
}
