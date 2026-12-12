import { useCallback, useSyncExternalStore } from 'react'
import { languages, saveLanguageChoice, storedLanguageChoice, subscribeLanguageChoice, type LanguageChoice } from '../i18n'

/** The stored language choice and a setter that saves and applies it; every switch stays in step. */
export function useLanguageChoice(): [LanguageChoice, (next: LanguageChoice) => void] {
  const choice = useSyncExternalStore(subscribeLanguageChoice, storedLanguageChoice)
  const choose = useCallback((next: LanguageChoice) => saveLanguageChoice(next), [])
  return [choice, choose]
}

export const languageChoices: LanguageChoice[] = ['system', ...languages]
