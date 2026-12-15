import type { TFunction } from 'i18next'
import { ApiError } from '../api/client'

const known = [
  'immich_not_configured',
  'immich_unreachable',
  'immich_unauthorized',
  'immich_not_found',
  'immich_too_large',
  'immich_redirect',
  'immich_not_immich',
  'immich_not_a_photo',
  'immich_error',
  'import_failed',
  'image_too_many_pixels',
] as const

/** What went wrong with Immich, in the active language. */
export function immichErrorText(t: TFunction, code: string, permission = ''): string {
  if (code === 'immich_permission') return t('immich.error.permission', { permission })
  if ((known as readonly string[]).includes(code)) return t(`immich.error.${code as (typeof known)[number]}`)
  return t('immich.error.immich_error')
}

/** The text for an error thrown by an Immich endpoint. */
export function immichError(t: TFunction, error: unknown): string {
  if (error instanceof ApiError && error.code) return immichErrorText(t, error.code, error.permission)
  if (error instanceof Error) return t('common.saveFailed', { message: error.message })
  return t('common.loadFailed')
}
