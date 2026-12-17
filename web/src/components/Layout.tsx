import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { GopherCredit } from './GopherCredit'
import { matchPath, NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { getAuthState, logout } from '../api/client'
import { useShortcuts } from '../hooks/useShortcuts'
import { clearUserData } from '../lib/queryClient'
import { AccountMenu } from './AccountMenu'
import { NavSheet } from './NavSheet'
import { ShortcutsHelp } from './ShortcutsHelp'
import { UpdateNotice } from './UpdateNotice'
import {
  BookIcon,
  ChartIcon,
  CheckIcon,
  HeirloomIcon,
  MapIcon,
  HomeIcon,
  MoreIcon,
  LinkIcon,
  PeopleIcon,
  PhotoIcon,
  ResearchIcon,
  SettingsIcon,
  ShareIcon,
  TranscribeIcon,
  SourceIcon,
  TransferIcon,
  TreeIcon,
} from './icons'

// The phone bar has room for five: four pages and More, whose sheet lists the
// rest. A `short` label fits the narrow phone columns (64px at 320px) at the
// 14px minimum without wrapping; German "Stammbaum" needs one.
const navItems = [
  { to: '/', key: 'nav.dashboard', Icon: HomeIcon, end: true, phone: true },
  { to: '/people', key: 'nav.people', Icon: PeopleIcon, end: false, phone: true },
  { to: '/tree', key: 'nav.tree', short: 'nav.treeShort', Icon: TreeIcon, end: false, phone: true },
  { to: '/sources', key: 'nav.sources', Icon: SourceIcon, end: false, phone: true },
  { to: '/media', key: 'nav.media', Icon: PhotoIcon, end: false, phone: false },
  { to: '/stories', key: 'nav.stories', Icon: BookIcon, end: false, phone: false },
  { to: '/heirlooms', key: 'nav.heirlooms', Icon: HeirloomIcon, end: false, phone: false },
  { to: '/map', key: 'nav.map', Icon: MapIcon, end: false, phone: false },
  { to: '/stats', key: 'nav.stats', Icon: ChartIcon, end: false, phone: false },
  { to: '/transcribe', key: 'nav.transcribe', Icon: TranscribeIcon, end: false, phone: false },
  { to: '/research', key: 'nav.research', Icon: ResearchIcon, end: false, phone: false },
  { to: '/relationship', key: 'nav.relationship', Icon: LinkIcon, end: false, phone: false },
  { to: '/quality', key: 'nav.quality', Icon: CheckIcon, end: false, phone: false },
  { to: '/sharing', key: 'nav.sharing', Icon: ShareIcon, end: false, phone: false },
  { to: '/import-export', key: 'nav.importExport', Icon: TransferIcon, end: false, phone: false },
  { to: '/settings', key: 'nav.settings', Icon: SettingsIcon, end: false, phone: false },
] as const

const sheetItems = navItems.filter((item) => !item.phone)

const tabClass = (active: boolean) =>
  [
    'relative flex min-h-14 flex-col items-center justify-center gap-1 px-0.5 py-1 text-sm font-medium md:min-h-control md:flex-row md:justify-start md:gap-3 md:rounded-lg md:px-3 md:py-1.5',
    active
      ? 'bg-sidebar-active text-sidebar-active-ink before:absolute before:inset-x-3 before:top-0 before:h-0.5 before:rounded-full before:bg-sidebar-mark md:before:inset-x-auto md:before:inset-y-2 md:before:left-0 md:before:h-auto md:before:w-0.5'
      : 'text-sidebar-muted hover:bg-sidebar-hover hover:text-sidebar-ink',
  ].join(' ')

export function Layout() {
  const { t } = useTranslation()
  const location = useLocation()
  const mainRef = useRef<HTMLElement>(null)
  const firstRender = useRef(true)
  const queryClient = useQueryClient()
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const logoutMutation = useMutation({
    mutationFn: logout,
    onSuccess: () => {
      // Drop everything the previous user loaded, but keep the auth query
      // mounted so its refetch switches to the login screen.
      clearUserData(queryClient)
      void queryClient.invalidateQueries({ queryKey: ['auth'] })
    },
  })
  const user = auth.data?.user
  const navigate = useNavigate()
  const [help, setHelp] = useState(false)
  const onPeople = location.pathname === '/people'
  // Keyed to the page it opened on, so any navigation closes the sheet,
  // the browser's back button included.
  const [moreOpenOn, setMoreOpenOn] = useState<string | null>(null)
  const moreOpen = moreOpenOn === location.pathname
  const moreRef = useRef<HTMLButtonElement>(null)
  const inSheet = sheetItems.some(({ to, end }) => matchPath({ path: to, end }, location.pathname))

  // The people page handles "/" and "n" itself; elsewhere they go there.
  useShortcuts({
    '?': () => setHelp(true),
    ...(onPeople
      ? {}
      : {
          '/': () => {
            // A page with its own search box, like the tree chart, keeps "/" for it.
            const local = document.querySelector<HTMLElement>('[data-page-search]')
            if (local) {
              local.focus()
              return
            }
            navigate('/people')
            setTimeout(() => document.getElementById('people-search')?.focus(), 50)
          },
          n: () => navigate('/people?new=1'),
        }),
  })

  // Screen readers get no page-load event on client-side navigation, so focus
  // goes to the new page's heading; on the initial load it stays put. Links
  // inside `data-keep-focus` switch a part of the page, such as the tabs of
  // Settings, and keep the focus where it is.
  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    if (document.activeElement?.closest('[data-keep-focus]')) return
    const heading = mainRef.current?.querySelector<HTMLElement>('h1')
    ;(heading ?? mainRef.current)?.focus()
  }, [location.pathname])

  const brand = (
    <>
      <img src="/icons/logo-64.png" alt="" width={32} height={32} className="size-8" />
      <span className="font-display text-lg font-semibold tracking-tight">{t('app.name')}</span>
    </>
  )

  return (
    <div className="min-h-dvh bg-ground text-slate-900 print:min-h-0 dark:text-slate-100">
      <a
        href="#main"
        className="sr-only print:hidden focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-brand-700 focus:px-4 focus:py-3 focus:text-white"
      >
        {t('app.skipToContent')}
      </a>

      <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-slate-200 bg-surface/95 px-4 backdrop-blur print:hidden md:ml-60 md:px-8 dark:border-slate-800">
        <div className="flex items-center gap-2 text-slate-900 md:hidden dark:text-white">{brand}</div>
        {auth.data?.tree && (
          <span className="hidden truncate border-l border-slate-300 pl-3 text-slate-600 sm:inline md:border-0 md:pl-0 md:font-medium dark:border-slate-700 md:text-slate-800 dark:text-slate-400 md:dark:text-slate-200">
            {auth.data.tree.name}
          </span>
        )}
        {user && (
          <div className="ml-auto">
            <AccountMenu name={user.displayName || user.username} onLogOut={() => logoutMutation.mutate()} />
          </div>
        )}
      </header>

      <nav
        aria-label={t('app.mainNavigation')}
        data-bottom-bar
        className="gt-on-sidebar fixed inset-x-0 bottom-0 z-30 border-t border-sidebar-line bg-sidebar pb-[env(safe-area-inset-bottom)] text-sidebar-ink print:hidden md:top-0 md:right-auto md:flex md:w-60 md:flex-col md:overflow-y-auto md:border-t-0 md:border-r md:pb-0"
      >
        <div className="hidden h-14 shrink-0 items-center gap-2 px-6 md:flex">{brand}</div>
        <ul className="grid grid-cols-5 md:flex md:flex-col md:gap-0.5 md:px-3 md:py-2">
          {navItems.map((item) => {
            const { to, key, Icon, end, phone } = item
            const short = 'short' in item ? item.short : undefined
            return (
              <li key={to} className={phone ? undefined : 'hidden md:block'}>
                <NavLink to={to} end={end} className={({ isActive }) => tabClass(isActive)}>
                  <Icon />
                  {short ? (
                    <>
                      <span className="text-center tracking-tighter break-normal md:hidden">{t(short)}</span>
                      <span className="hidden md:inline">{t(key)}</span>
                    </>
                  ) : (
                    <span className="text-center tracking-tighter break-normal md:tracking-normal">{t(key)}</span>
                  )}
                </NavLink>
              </li>
            )
          })}
          <li className="md:hidden">
            <button
              ref={moreRef}
              type="button"
              aria-haspopup="dialog"
              aria-expanded={moreOpen}
              aria-current={inSheet ? 'true' : undefined}
              onClick={() => setMoreOpenOn(location.pathname)}
              className={`w-full ${tabClass(inSheet)}`}
            >
              <MoreIcon />
              <span className="text-center tracking-tighter break-normal">{t('nav.more')}</span>
            </button>
          </li>
        </ul>
        <GopherCredit tone="sidebar" className="mt-auto hidden px-6 pt-4 pb-6 md:block" />
      </nav>

      <main
        id="main"
        ref={mainRef}
        tabIndex={-1}
        className="min-w-0 px-4 pt-6 pb-24 focus:outline-none md:ml-60 md:px-8 md:pb-8 print:m-0 print:p-0"
      >
        <UpdateNotice />
        {logoutMutation.error && (
          <p role="alert" className="mb-6 font-medium text-red-700 dark:text-red-400">
            {t('app.logOutFailed', { message: logoutMutation.error.message })}
          </p>
        )}
        <Outlet />
      </main>
      <NavSheet open={moreOpen} onClose={() => setMoreOpenOn(null)} items={sheetItems} returnFocus={moreRef} />
      <ShortcutsHelp open={help} onClose={() => setHelp(false)} />
    </div>
  )
}
