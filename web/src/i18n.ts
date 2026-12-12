import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import de from './locales/de.json'
import en from './locales/en.json'

export const defaultNS = 'translation'
export const resources = { en: { translation: en }, de: { translation: de } } as const

/** The languages GoTree speaks, in the order the language switch offers them. */
export const languages = ['en', 'de'] as const
export type Language = (typeof languages)[number]
/** What the user chose: a language, or whatever the browser prefers. */
export type LanguageChoice = 'system' | Language

const storageKey = 'gotree-language'
const changeEvent = 'gotree:language'

const isLanguage = (v: unknown): v is Language => languages.includes(v as Language)

/** The first supported language in the browser's preferences, else English. */
export function browserLanguage(): Language {
  const prefs =
    typeof navigator === 'undefined' ? [] : navigator.languages?.length ? navigator.languages : [navigator.language]
  for (const tag of prefs) {
    const base = tag?.toLowerCase().split('-')[0]
    if (isLanguage(base)) return base
  }
  return 'en'
}

export function storedLanguageChoice(): LanguageChoice {
  try {
    const v = localStorage.getItem(storageKey)
    return isLanguage(v) ? v : 'system'
  } catch {
    return 'system'
  }
}

export const resolveLanguage = (choice: LanguageChoice): Language => (choice === 'system' ? browserLanguage() : choice)

/** Saves the choice in this browser and switches the UI to it. */
export function saveLanguageChoice(choice: LanguageChoice) {
  try {
    if (choice === 'system') localStorage.removeItem(storageKey)
    else localStorage.setItem(storageKey, choice)
  } catch {
    // Without storage the choice lasts until the page is reloaded.
  }
  void i18n.changeLanguage(resolveLanguage(choice))
  window.dispatchEvent(new Event(changeEvent))
}

/** Subscribes to choices made in this tab or another one. */
export function subscribeLanguageChoice(onChange: () => void): () => void {
  const onStorage = (e: StorageEvent) => {
    if (e.key !== storageKey && e.key !== null) return
    void i18n.changeLanguage(resolveLanguage(storedLanguageChoice()))
    onChange()
  }
  window.addEventListener(changeEvent, onChange)
  window.addEventListener('storage', onStorage)
  return () => {
    window.removeEventListener(changeEvent, onChange)
    window.removeEventListener('storage', onStorage)
  }
}

i18n.on('languageChanged', (lng) => {
  if (typeof document !== 'undefined') document.documentElement.lang = lng
})

if (typeof window !== 'undefined') {
  window.addEventListener('languagechange', () => {
    if (storedLanguageChoice() === 'system') void i18n.changeLanguage(browserLanguage())
  })
}

void i18n.use(initReactI18next).init({
  resources,
  lng: resolveLanguage(storedLanguageChoice()),
  fallbackLng: 'en',
  supportedLngs: languages,
  defaultNS,
  interpolation: { escapeValue: false },
})

export default i18n
