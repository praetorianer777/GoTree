import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { Navigate, NavLink, useParams } from 'react-router'
import { getAuthState } from '../api/client'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { ImmichSettings } from '../immich/ImmichSettings'
import { AccountSettings } from '../settings/AccountSettings'
import { Accounts } from '../settings/Accounts'
import { ApiTokens } from '../settings/ApiTokens'
import { AppearanceSettings } from '../settings/AppearanceSettings'
import { BackupSettings } from '../settings/BackupSettings'

const tabs = ['account', 'appearance', 'people', 'apps', 'backup'] as const
type Tab = (typeof tabs)[number]

/**
 * Settings in tabs, one route each. A tab only shows for those who may use
 * it; /settings and a tab someone may not open lead to the first one.
 */
export function SettingsPage() {
  const { t } = useTranslation()
  const { tab } = useParams()
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const user = auth.data?.user
  const tree = auth.data?.tree ?? null
  const admin = user?.role === 'admin'
  const owner = tree?.role === 'owner'
  const allowed: Record<Tab, boolean> = {
    account: true,
    appearance: true,
    people: admin || (owner && tree !== null),
    apps: tree !== null || admin,
    backup: admin,
  }
  const visible = tabs.filter((k) => allowed[k])
  const current = visible.find((k) => k === tab)
  if (!user) return null
  if (!current) return <Navigate to={`/settings/${visible[0]}`} replace />

  const label = t(`settings.tab_${current}`)
  return (
    <Page width="text" className="space-y-6">
      <PageHeading title={`${label} · ${t('settings.title')}`}>{t('settings.title')}</PageHeading>
      <nav aria-label={t('settings.sections')} data-keep-focus>
        <ul className="flex flex-wrap gap-2">
          {visible.map((k) => (
            <li key={k}>
              <NavLink
                to={`/settings/${k}`}
                className="inline-flex min-h-control items-center rounded-full border border-slate-500 px-4 font-medium text-slate-800 hover:bg-slate-100 aria-[current=page]:border-brand-700 aria-[current=page]:bg-brand-700 aria-[current=page]:text-white dark:text-slate-100 dark:hover:bg-slate-800 dark:aria-[current=page]:border-brand-100 dark:aria-[current=page]:bg-brand-100 dark:aria-[current=page]:text-brand-800"
              >
                {t(`settings.tab_${k}`)}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <div className="space-y-10">
        {current === 'account' && <AccountSettings />}
        {current === 'appearance' && <AppearanceSettings />}
        {current === 'people' && <Accounts kind="person" admin={admin} selfId={user.id} tree={tree} />}
        {current === 'apps' && (
          <>
            {tree && <ImmichSettings />}
            {(admin || owner) && <Accounts kind="service" admin={admin} selfId={user.id} tree={tree} />}
            {tree && <ApiTokens />}
          </>
        )}
        {current === 'backup' && <BackupSettings />}
      </div>
    </Page>
  )
}
