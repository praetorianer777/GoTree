import { useCallback, useEffect, useSyncExternalStore } from 'react'

/** Light, dark, or whatever the system prefers. */
export type Theme = 'system' | 'light' | 'dark'

/** The designed look: colours, fonts and radii. Each has a light and a dark variant. */
export type Palette = 'forest' | 'paper'

export const palettes: Palette[] = ['forest', 'paper']

const modeKey = 'gotree-theme'
const paletteKey = 'gotree-palette'
const darkQuery = '(prefers-color-scheme: dark)'
const changeEvent = 'gotree:appearance'

/** The browser's toolbar colour per palette, light and dark; the sidebar tone of each. */
const toolbar: Record<Palette, [string, string]> = {
  forest: ['#123326', '#0b1a13'],
  paper: ['#fbfaf7', '#1c1917'],
}

function read(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function write(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch {
    // Without storage the choice lasts until the page is reloaded.
  }
}

export function storedTheme(): Theme {
  const v = read(modeKey)
  return v === 'light' || v === 'dark' ? v : 'system'
}

export function storedPalette(): Palette {
  return read(paletteKey) === 'paper' ? 'paper' : 'forest'
}

/** Applies the mode and palette to <html>, the same way public/theme.js does at load. */
export function applyAppearance(theme: Theme = storedTheme(), palette: Palette = storedPalette()) {
  const dark = theme === 'dark' || (theme === 'system' && !!window.matchMedia?.(darkQuery).matches)
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  root.dataset.theme = palette
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', toolbar[palette][dark ? 1 : 0])
}

function announce() {
  window.dispatchEvent(new Event(changeEvent))
}

export function saveTheme(theme: Theme) {
  write(modeKey, theme === 'system' ? null : theme)
  applyAppearance(theme, storedPalette())
  announce()
}

export function savePalette(palette: Palette) {
  write(paletteKey, palette === 'forest' ? null : palette)
  applyAppearance(storedTheme(), palette)
  announce()
}

/** Follows system changes while the theme is "system"; returns the unsubscribe. */
export function watchSystemTheme(getTheme: () => Theme): () => void {
  const mq = window.matchMedia?.(darkQuery)
  if (!mq) return () => {}
  const onChange = () => {
    if (getTheme() === 'system') applyAppearance('system', storedPalette())
  }
  mq.addEventListener('change', onChange)
  return () => mq.removeEventListener('change', onChange)
}

function subscribeDark(onChange: () => void): () => void {
  const observer = new MutationObserver(onChange)
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'data-theme'] })
  return () => observer.disconnect()
}

/** Whether the app is dark right now, which may differ from the system setting. */
export function useDark(): boolean {
  return useSyncExternalStore(subscribeDark, () => document.documentElement.classList.contains('dark'))
}

/** The palette shown right now. */
export function usePalette(): Palette {
  return useSyncExternalStore(subscribeDark, () =>
    document.documentElement.dataset.theme === 'paper' ? 'paper' : 'forest',
  )
}

// Every control that shows a choice, here and in other tabs, follows a change
// made by any of them: the account menu and Settings stay in step.
function subscribeChoice(onChange: () => void): () => void {
  const onStorage = (e: StorageEvent) => {
    if (e.key !== modeKey && e.key !== paletteKey && e.key !== null) return
    applyAppearance()
    onChange()
  }
  window.addEventListener(changeEvent, onChange)
  window.addEventListener('storage', onStorage)
  return () => {
    window.removeEventListener(changeEvent, onChange)
    window.removeEventListener('storage', onStorage)
  }
}

/**
 * The stored mode choice and a setter that saves and applies it. While the
 * choice is "system", the app follows changes to the system setting.
 */
export function useThemeChoice(): [Theme, (next: Theme) => void] {
  const theme = useSyncExternalStore(subscribeChoice, storedTheme)
  useEffect(() => watchSystemTheme(storedTheme), [])
  const choose = useCallback((next: Theme) => saveTheme(next), [])
  return [theme, choose]
}

/** The stored palette choice and a setter that saves and applies it. */
export function usePaletteChoice(): [Palette, (next: Palette) => void] {
  const palette = useSyncExternalStore(subscribeChoice, storedPalette)
  const choose = useCallback((next: Palette) => savePalette(next), [])
  return [palette, choose]
}
