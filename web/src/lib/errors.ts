import { ApiError } from '../api/client'

/**
 * Field errors from a 422, and a form-level message for anything else:
 * other failures, and errors for fields the form does not show next to a
 * field. `shown` lists the fields that it does.
 */
export function formErrors(error: unknown, fallback: (message: string) => string, shown: readonly string[]) {
  if (error instanceof ApiError && Object.keys(error.fields).length > 0) {
    const rest = Object.entries(error.fields)
      .filter(([field]) => !shown.includes(field))
      .map(([, message]) => message)
    return { fields: error.fields, form: rest.length > 0 ? fallback(rest.join('; ')) : null }
  }
  if (error instanceof Error) return { fields: {} as Record<string, string>, form: fallback(error.message) }
  return { fields: {} as Record<string, string>, form: null }
}
