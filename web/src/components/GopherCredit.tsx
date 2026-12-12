import { Trans } from 'react-i18next'

const tones = {
  default: ['text-slate-600 dark:text-slate-400', 'underline hover:text-slate-900 dark:hover:text-white'],
  sidebar: ['text-sidebar-muted', 'underline hover:text-sidebar-ink'],
  // On a phone below the form, from md up on the dark sign-in panel.
  auth: [
    'text-slate-600 dark:text-slate-400 md:text-panel-muted md:dark:text-panel-muted',
    'underline hover:text-slate-900 dark:hover:text-white md:hover:text-panel-ink md:dark:hover:text-panel-ink',
  ],
}

/** The CC BY 4.0 attribution the logo needs wherever it is shown. */
export function GopherCredit({ className = '', tone = 'default' }: { className?: string; tone?: keyof typeof tones }) {
  const [text, link] = tones[tone]
  return (
    <p className={`text-legal ${text} ${className}`}>
      <Trans
        i18nKey="app.gopherCredit"
        components={{
          // biome-ignore lint/a11y/useAnchorContent: Trans fills in the content
          // eslint-disable-next-line jsx-a11y/anchor-has-content
          author: <a href="https://reneefrench.blogspot.com/" className={link} />,
          // biome-ignore lint/a11y/useAnchorContent: Trans fills in the content
          // eslint-disable-next-line jsx-a11y/anchor-has-content
          license: <a href="https://creativecommons.org/licenses/by/4.0/" className={link} />,
        }}
      />
    </p>
  )
}
