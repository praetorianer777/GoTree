import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { getAuthState } from '../api/client'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { ImmichSettings } from '../immich/ImmichSettings'
import { AccountSettings } from '../settings/AccountSettings'
import { ApiTokens } from '../settings/ApiTokens'
import { AppearanceSettings } from '../settings/AppearanceSettings'
import { TreeMembers } from '../settings/TreeMembers'
import { UsersAdmin } from '../settings/UsersAdmin'

export function SettingsPage() {
  const { t } = useTranslation()
  const auth = useQuery({ queryKey: ['auth'], queryFn: ({ signal }) => getAuthState(signal), staleTime: Infinity })
  const user = auth.data?.user
  const tree = auth.data?.tree ?? null
  const admin = user?.role === 'admin'
  return (
    <Page width="text" className="space-y-10">
      <PageHeading title={t('settings.title')}>{t('settings.title')}</PageHeading>
      <AccountSettings />
      <AppearanceSettings />
      {tree && <ImmichSettings />}
      {user && tree && (tree.role === 'owner' || admin) && (
        <TreeMembers treeId={tree.id} treeName={tree.name} selfId={user.id} />
      )}
      {user && admin && <UsersAdmin selfId={user.id} tree={tree} />}
      {tree && <ApiTokens />}
    </Page>
  )
}
