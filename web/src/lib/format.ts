import i18n from '../i18n'

/** A calendar day in the active language, e.g. "11.12.2026" in German. */
export const formatDay = (date: Date | string) => new Date(date).toLocaleDateString(i18n.language)

/** A number with the active language's decimal mark, e.g. "2,5" in German. */
export const formatNumber = (n: number, fractionDigits?: number) =>
  new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: fractionDigits,
    maximumFractionDigits: fractionDigits ?? 1,
  }).format(n)
