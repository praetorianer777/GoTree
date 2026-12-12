import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { AnimatedLogo } from '../components/AnimatedLogo'
import { GopherCredit } from '../components/GopherCredit'
import { LanguageLinks } from '../components/Language'
import { PageHeading } from '../components/PageHeading'

const projectUrl = 'https://github.com/praetorianer777/GoTree'

/**
 * The frame of the sign-in pages: a dark panel with the logo and the tagline
 * beside the form, which on a phone shrinks to a band above it.
 */
export function AuthCard({ title, intro, children }: { title: string; intro?: string; children: ReactNode }) {
  const { t } = useTranslation()
  return (
    <div className="min-h-dvh bg-auth-ground text-slate-900 md:grid md:grid-cols-2 md:grid-rows-[1fr_auto] dark:text-slate-100">
      <header className="gt-on-panel dark relative isolate flex items-center justify-center overflow-hidden border-b-4 border-panel-bar bg-panel px-4 py-3 md:justify-start md:border-b-0 text-panel-ink md:col-start-1 md:row-start-1 md:flex-col md:items-start md:gap-0 md:px-12 md:pt-10 md:pb-0 lg:px-16">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -z-10 hidden md:block"
          style={{
            left: '50%',
            top: '34%',
            width: '44rem',
            height: '44rem',
            transform: 'translate(-50%, -50%)',
            background: 'radial-gradient(closest-side, var(--gt-panel-glow), transparent)',
          }}
        />
        <AnimatedLogo
          variant="mark"
          onDark
          className="size-16 shrink-0 md:mx-auto md:mt-[4vh] md:size-auto md:w-[min(26rem,70%)]"
        />
        <div className="hidden md:mt-auto md:block md:pt-10">
          <div className="h-1 w-14 rounded-full bg-panel-bar" />
          {/* A display line, not running text, so it keeps its tight leading. */}
          <div className="mt-6 max-w-[16ch] font-display text-[2.441rem] leading-[1.15] font-semibold tracking-tight text-panel-ink lg:text-[3.052rem]">
            {t('auth.tagline')}
          </div>
        </div>
      </header>

      <main
        id="main"
        className="flex flex-col items-center px-4 pt-8 pb-6 md:col-start-2 md:row-span-2 md:row-start-1 md:min-h-dvh md:justify-center md:px-8 md:pb-10"
      >
        <div className="w-full max-w-sm space-y-6">
          <div className="flex flex-col items-center text-center">
            <div className="flex items-center gap-2">
              <img src="/icons/logo-64.png" alt="" width={36} height={36} className="size-9" />
              <span className="font-display text-2xl font-semibold tracking-tight text-slate-900 dark:text-white">
                {t('app.name')}
              </span>
            </div>
            <span className="mt-1 text-sm text-slate-600 dark:text-slate-400">{t('auth.subtitle')}</span>
          </div>
          <div className="space-y-1">
            <PageHeading title={title}>{title}</PageHeading>
            {intro && <p className="text-slate-600 dark:text-slate-400">{intro}</p>}
          </div>
          <div className="rounded-xl border border-slate-200 bg-surface p-6 shadow-sm dark:border-slate-800">
            {children}
          </div>
        </div>
      </main>

      {/* One footer for both layouts: below the form on a phone, at the foot
          of the dark panel from md up. */}
      <footer className="flex flex-col items-center gap-2 px-4 pb-8 text-center md:col-start-1 md:row-start-2 md:flex-row md:items-end md:justify-between md:gap-6 md:bg-panel md:px-12 md:pt-12 md:pb-10 md:text-left lg:px-16 md:[--gt-focus:var(--gt-panel-focus)]">
        <div className="flex flex-col items-center gap-1 md:items-start">
          <LanguageLinks
            className="text-slate-800 dark:text-slate-200 md:-ml-2 md:text-panel-ink md:dark:text-panel-ink"
            buttonClassName="hover:underline"
          />
          <a
            href={projectUrl}
            className="inline-flex min-h-control items-center text-sm font-medium text-slate-800 underline underline-offset-4 dark:text-slate-200 md:text-panel-ink md:dark:text-panel-ink"
          >
            {t('auth.about')}
          </a>
        </div>
        <GopherCredit tone="auth" className="max-w-xs md:text-right" />
      </footer>
    </div>
  )
}
