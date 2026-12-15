import type { TFunction } from 'i18next'
import { ApiError } from '../api/client'

export interface Tree {
  id: number
  name: string
}

/** What a person or service account is called in lists and dialogs. */
export const nameOf = (a: { displayName: string; username: string }) => a.displayName || a.username

export const fieldsOf = (err: unknown) => (err instanceof ApiError ? err.fields : {})
export const failure = (t: TFunction, err: Error | null) =>
  err && Object.keys(fieldsOf(err)).length === 0 ? t('common.saveFailed', { message: err.message }) : null

const passwordAlphabet = 'abcdefghjkmnpqrstuvwxyz23456789'

/** A temporary password that is easy to read out: three groups of four. */
export function suggestPassword() {
  // Bytes from 248 up are dropped so that every character is equally likely.
  const chars = [...crypto.getRandomValues(new Uint8Array(48))]
    .filter((b) => b < 248)
    .slice(0, 12)
    .map((b) => passwordAlphabet[b % passwordAlphabet.length])
  return [0, 4, 8].map((i) => chars.slice(i, i + 4).join('')).join('-')
}

/** A username suggestion from a display name: its first word, in plain lowercase letters. */
export function suggestUsername(displayName: string) {
  return (displayName.trim().split(/\s+/)[0] ?? '')
    .normalize('NFKD')
    .replace(/ß/g, 'ss')
    .toLowerCase()
    .replace(/[^a-z0-9._-]/g, '')
    .slice(0, 64)
}
