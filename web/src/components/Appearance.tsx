import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { palettes, usePaletteChoice, useThemeChoice, type Palette } from '../lib/theme'
import { modes } from './modes'

const segment =
  'flex min-h-control flex-1 cursor-pointer items-center justify-center gap-2 rounded-md px-3 text-sm whitespace-nowrap break-normal font-medium text-slate-700 hover:bg-slate-100 has-[:checked]:bg-brand-700 has-[:checked]:text-white has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-[var(--gt-focus)] has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-solid dark:text-slate-200 dark:hover:bg-slate-800'

/**
 * System, light or dark as a row of radio buttons. The account menu offers
 * the same choice; both stay in step.
 */
export function ModeSwitch({ className = '', showLegend = false }: { className?: string; showLegend?: boolean }) {
  const { t } = useTranslation()
  const [theme, setTheme] = useThemeChoice()
  const name = useId()
  return (
    <fieldset className={className}>
      <legend className={showLegend ? 'mb-2 font-semibold' : 'sr-only'}>{t('theme.mode')}</legend>
      <div className="flex flex-wrap gap-1 rounded-lg border border-slate-300 bg-surface p-1 dark:border-slate-700">
        {modes.map(({ value, Icon }) => (
          <label key={value} className={segment}>
            <input
              type="radio"
              name={name}
              value={value}
              className="sr-only"
              checked={theme === value}
              onChange={() => setTheme(value)}
            />
            <Icon />
            {t(`theme.${value}`)}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/** A miniature of a theme: sidebar, ground, a card and the accent. */
function Swatch({ palette }: { palette: Palette }) {
  const look = {
    forest: { sidebar: '#123326', ground: '#f5f6f3', card: '#ffffff', line: '#d6dfd8', accent: '#b45309' },
    paper: { sidebar: '#ffffff', ground: '#fbfaf7', card: '#ffffff', line: '#e7e5e4', accent: '#047857' },
  }[palette]
  return (
    <svg
      viewBox="0 0 120 72"
      className="h-auto w-full rounded-md border border-slate-300 dark:border-slate-700"
      aria-hidden="true"
    >
      <rect width="120" height="72" fill={look.ground} />
      <rect width="30" height="72" fill={look.sidebar} stroke={look.line} />
      <rect
        x="6"
        y="10"
        width="18"
        height="4"
        rx="2"
        fill={palette === 'forest' ? '#e4ece6' : '#44403c'}
        opacity="0.7"
      />
      <rect x="6" y="20" width="18" height="4" rx="2" fill={palette === 'forest' ? '#1e4a38' : '#d1fae5'} />
      <rect
        x="6"
        y="30"
        width="18"
        height="4"
        rx="2"
        fill={palette === 'forest' ? '#e4ece6' : '#44403c'}
        opacity="0.7"
      />
      <rect
        x="40"
        y="12"
        width="70"
        height="44"
        rx={palette === 'forest' ? 5 : 4}
        fill={look.card}
        stroke={look.line}
      />
      <rect x="48" y="20" width="34" height="5" rx="2" fill="#1c1917" opacity="0.8" />
      <rect x="48" y="30" width="50" height="3" rx="1.5" fill="#78716c" opacity="0.6" />
      <rect x="48" y="42" width="24" height="8" rx="3" fill={look.accent} />
    </svg>
  )
}

/** Forest or Paper & ink, as radio cards with a preview of each. */
export function PaletteSwitch() {
  const { t } = useTranslation()
  const [palette, setPalette] = usePaletteChoice()
  const name = useId()
  return (
    <fieldset>
      <legend className="mb-2 font-semibold">{t('theme.palette')}</legend>
      <div className="grid gap-3 sm:grid-cols-2">
        {palettes.map((p) => (
          <label
            key={p}
            className="flex cursor-pointer flex-col gap-3 rounded-xl border border-slate-300 bg-surface p-3 hover:border-slate-500 has-[:checked]:border-brand-700 has-[:checked]:ring-2 has-[:checked]:ring-brand-700 has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-[var(--gt-focus)] has-[:focus-visible]:outline-solid dark:border-slate-700 dark:hover:border-slate-500 dark:has-[:checked]:border-brand-100 dark:has-[:checked]:ring-brand-100"
          >
            <Swatch palette={p} />
            <span className="flex items-start gap-3">
              <input
                type="radio"
                name={name}
                value={p}
                checked={palette === p}
                onChange={() => setPalette(p)}
                className="mt-1 size-4 shrink-0 accent-brand-700"
              />
              <span>
                <span className="block font-semibold">{t(`theme.palettes.${p}.name`)}</span>
                <span className="block text-sm text-slate-600 dark:text-slate-400">
                  {t(`theme.palettes.${p}.description`)}
                </span>
              </span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
