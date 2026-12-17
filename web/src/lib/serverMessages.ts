import i18n from '../i18n'
import en from '../locales/en.json'

// The server answers in English. Its messages are listed verbatim under
// serverError in en.json, so the English text works as the error code. A
// message with a number in it, such as an upload limit, is listed with a
// placeholder for the number.
const entries = Object.entries(en.serverError)
const keyByText = new Map(entries.filter(([, text]) => !text.includes('{{')).map(([key, text]) => [text, key]))
const patterns = entries
  .filter(([, text]) => text.includes('{{'))
  .map(([key, text]) => {
    const names: string[] = []
    const source = text
      .split(/\{\{(\w+)\}\}/)
      .map((part, i) => {
        if (i % 2 === 0) return part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
        names.push(part)
        return '(.+?)'
      })
      .join('')
    return { key, names, re: new RegExp(`^${source}$`) }
  })

/** A server message in the active language; messages without a translation stay English. */
export function localizeServerMessage(message: string): string {
  const key = keyByText.get(message)
  if (key) return i18n.t(`serverError.${key}` as 'serverError.required')
  for (const { key, names, re } of patterns) {
    const m = re.exec(message)
    if (m) {
      const values = Object.fromEntries(names.map((name, i) => [name, m[i + 1]]))
      return i18n.t(`serverError.${key}` as 'serverError.required', values)
    }
  }
  return message
}

export function localizeFields(fields: Record<string, string>): Record<string, string> {
  return Object.fromEntries(Object.entries(fields).map(([field, message]) => [field, localizeServerMessage(message)]))
}
