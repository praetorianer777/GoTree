import type { TFunction } from 'i18next'

const months = ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC']

/** One calendar date such as "12 MAR 1850", "@#DJULIAN@ 1731/32" or "50 B.C."; null when it is not one. */
function single(t: TFunction, locale: string, text: string): string | null {
  let s = text.trim()
  let julian = false
  const calendar = s.match(/^@#D([A-Z ]+)@\s*/)
  if (calendar) {
    if (calendar[1] === 'JULIAN') julian = true
    else if (calendar[1] !== 'GREGORIAN') return null
    s = s.slice(calendar[0].length)
  }
  const m = s.match(/^(?:(\d{1,2}) )?(?:([A-Z]{3}) )?(\d{1,4})(\/\d{2})?( B\.C\.)?$/)
  if (!m) return null
  const [, dayText, monthText, yearText, dual, bc] = m
  const month = monthText ? months.indexOf(monthText) : -1
  if ((monthText && month < 0) || (dayText && month < 0)) return null
  const year = Number(yearText)

  let out = String(year)
  if (month >= 0) {
    const d = new Date(Date.UTC(2000, month, dayText ? Number(dayText) : 1))
    // Date.UTC maps years below 100 to 19xx; setUTCFullYear does not.
    d.setUTCFullYear(year)
    const opts: Intl.DateTimeFormatOptions = { timeZone: 'UTC', year: 'numeric', month: 'long' }
    if (dayText) opts.day = 'numeric'
    out = new Intl.DateTimeFormat(locale, opts).format(d)
  }
  if (dual) out = out.replace(String(year), `${year}${dual}`)
  if (bc) out = t('gedDate.bc', { date: out })
  if (julian) out = t('gedDate.julian', { date: out })
  return out
}

/**
 * A normalized GEDCOM date in the words of the active language, e.g.
 * "ABT 12 MAR 1850" as "um 12. März 1850". Languages whose gedDate.format is
 * "gedcom" show the GEDCOM form, which English genealogy programs use too;
 * anything that does not parse is returned as it is.
 */
export function gedcomDate(t: TFunction, raw: string): string {
  const locale = t('gedDate.format')
  if (!raw || locale === 'gedcom') return raw
  const s = raw.trim()
  const one = (x: string) => single(t, locale, x)
  const pair = (a: string, b: string, key: 'gedDate.between' | 'gedDate.fromTo') => {
    const from = one(a)
    const to = one(b)
    return from && to ? t(key, { from, to }) : null
  }
  let m: RegExpMatchArray | null
  let out: string | null
  if ((m = s.match(/^BET (.+) AND (.+)$/))) out = pair(m[1]!, m[2]!, 'gedDate.between')
  else if ((m = s.match(/^FROM (.+) TO (.+)$/))) out = pair(m[1]!, m[2]!, 'gedDate.fromTo')
  else if ((m = s.match(/^(ABT|CAL|EST|BEF|AFT|FROM|TO) (.+)$/))) {
    const date = one(m[2]!)
    const key = {
      ABT: 'gedDate.about',
      CAL: 'gedDate.calculated',
      EST: 'gedDate.estimated',
      BEF: 'gedDate.before',
      AFT: 'gedDate.after',
      FROM: 'gedDate.from',
      TO: 'gedDate.to',
    }[m[1]!] as 'gedDate.about'
    out = date && t(key, { date })
  } else if ((m = s.match(/^INT (.+?) \((.*)\)$/))) {
    const date = one(m[1]!)
    out = date && t('gedDate.interpreted', { date, phrase: m[2] })
  } else if ((m = s.match(/^\((.*)\)$/))) out = m[1]!
  else out = one(s)
  return out ?? raw
}
