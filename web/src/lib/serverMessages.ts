import i18n from '../i18n'
import en from '../locales/en.json'

// The server answers in English. Its messages are listed verbatim under
// serverError in en.json, so the English text works as the error code.
const keyByText = new Map(Object.entries(en.serverError).map(([key, text]) => [text, key]))

/** A server message in the active language; messages without a translation stay English. */
export function localizeServerMessage(message: string): string {
  const key = keyByText.get(message)
  return key ? i18n.t(`serverError.${key}` as 'serverError.required') : message
}

export function localizeFields(fields: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(fields).map(([field, message]) => [field, localizeServerMessage(message)]))
}
