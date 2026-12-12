import type { TFunction } from 'i18next'
import type { Custody } from '../api/types'
import { gedcomDate } from '../lib/gedcomDate'

/** "1920 – 1965", "since 1965" or "" for a custody entry. */
export function custodyPeriod(t: TFunction, c: Pick<Custody, 'fromDate' | 'toDate'>): string {
  const from = gedcomDate(t, c.fromDate)
  const to = gedcomDate(t, c.toDate)
  if (from && to) return t('heirloom.period', { from, to })
  if (from) return t('heirloom.since', { from })
  if (to) return t('heirloom.until', { to })
  return ''
}
