// Runs before the app renders, so the first paint already has the chosen
// mode and palette instead of flashing the defaults first. Kept in sync with
// src/lib/theme.ts, and for the language with src/i18n.ts.
;(() => {
  let mode = 'system'
  let palette = 'forest'
  let lang = null
  try {
    mode = localStorage.getItem('gotree-theme') || 'system'
    palette = localStorage.getItem('gotree-palette') === 'paper' ? 'paper' : 'forest'
    lang = localStorage.getItem('gotree-language')
  } catch {
    // Storage can be blocked; the system mode and Forest are the fallback.
  }
  const dark = mode === 'dark' || (mode === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  root.dataset.theme = palette
  if (!lang) {
    const prefs = navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language]
    lang = prefs.map((l) => (l || '').toLowerCase().split('-')[0]).find((l) => l === 'en' || l === 'de') || 'en'
  }
  if (lang === 'en' || lang === 'de') root.lang = lang
  const toolbar = { forest: ['#123326', '#0b1a13'], paper: ['#fbfaf7', '#1c1917'] }[palette]
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', toolbar[dark ? 1 : 0])
})()
