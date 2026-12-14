import type { ReactNode } from 'react'

// Literal class strings, so Tailwind finds them when it scans the sources.
const widths = {
  text: 'max-w-3xl',
  media: 'max-w-5xl',
  person: 'max-w-4xl xl:max-w-[88rem]',
  stats: 'max-w-4xl xl:max-w-[100rem]',
  list: '@container max-w-3xl xl:max-w-[100rem] 2xl:max-w-[132rem]',
  gallery: 'max-w-5xl xl:max-w-[100rem] 2xl:max-w-[132rem]',
  dashboard: '@container max-w-7xl 2xl:max-w-[120rem]',
  full: '',
} as const

export type PageWidth = keyof typeof widths

/**
 * The box every page's content sits in: capped at the width its kind of
 * content reads best at, and centred in the main area once the window is
 * wider than that.
 *
 * - `text`: forms, settings and detail pages of running text
 * - `media`: a single photo or document with its details
 * - `person`: the person page, two columns from xl
 * - `stats`: the statistics figures, two by two from xl
 * - `list`: lists that flow into columns (`gt-list-columns`) as they widen
 * - `gallery`: thumbnails and the map, which use any width they get
 * - `dashboard`: the home page's cards, three columns once there is room
 * - `full`: canvases such as the tree and the wall chart
 */
export function Page({
  width,
  as: Tag = 'div',
  className,
  children,
}: {
  width: PageWidth
  as?: 'div' | 'article'
  className?: string
  children: ReactNode
}) {
  return (
    <Tag data-page={width} className={['mx-auto w-full', widths[width], className].filter(Boolean).join(' ')}>
      {children}
    </Tag>
  )
}
