import type { TFunction } from 'i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  addMember,
  deleteUser,
  listMembers,
  listUsers,
  removeMember,
  setMemberRole,
  updateUser,
} from '../api/endpoints'
import type { TreeRole, UserKind, UserSummary } from '../api/types'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { SelectField } from '../components/Field'
import { MenuButton, type MenuAction } from '../components/MenuButton'
import { formatDay } from '../lib/format'
import {
  AddExistingDialog,
  InviteDialog,
  NewServiceDialog,
  RenameDialog,
  ResetPasswordDialog,
  TokensDialog,
  YourPassword,
} from './accountDialogs'
import { fieldsOf, nameOf, type Tree } from './accountHelpers'
import { treeRoles } from './treeRoles'

/**
 * One account in the list. Administrators see every account with its
 * details (`user`); tree owners see only the tree's members.
 */
interface Row {
  id: number
  username: string
  displayName: string
  kind: UserKind
  role: TreeRole | ''
  disabled: boolean
  user?: UserSummary
}

type PendingKind = 'disable' | 'enable' | 'delete' | 'remove' | 'makeAdmin' | 'removeAdmin'
type Pending = { kind: PendingKind; row: Row }

/**
 * People or service accounts with their access to the current tree. With
 * `admin`, every account of the instance and everything an administrator
 * may do; otherwise, for tree owners, the tree's members and their roles.
 */
export function Accounts({
  kind,
  admin,
  selfId,
  tree,
}: {
  kind: UserKind
  admin: boolean
  selfId: number
  tree: Tree | null
}) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const users = useQuery({ queryKey: ['users'], queryFn: ({ signal }) => listUsers(signal), enabled: admin })
  const members = useQuery({
    queryKey: ['members', tree?.id],
    queryFn: ({ signal }) => listMembers(tree!.id, signal),
    enabled: !admin && tree !== null,
  })
  const [dialog, setDialog] = useState<
    | { kind: 'invite' | 'addExisting' | 'newService' }
    | { kind: 'rename' | 'reset' | 'tokens'; user: UserSummary }
    | null
  >(null)
  const [pending, setPending] = useState<Pending | null>(null)

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['users'] })
    void queryClient.invalidateQueries({ queryKey: ['members'] })
    void queryClient.invalidateQueries({ queryKey: ['auth'] })
  }
  const setRole = useMutation({
    mutationFn: async ({ row, role }: { row: Row; role: TreeRole }) => {
      if (!tree) return
      if (row.role === '') await addMember(tree.id, row.username, role)
      else await setMemberRole(tree.id, row.id, role)
    },
    onSettled: refresh,
  })
  const [currentPassword, setCurrentPassword] = useState('')
  const act = useMutation({
    mutationFn: async ({ kind, row }: Pending) => {
      switch (kind) {
        case 'delete':
          return deleteUser(row.id)
        case 'remove':
          return tree && removeMember(tree.id, row.id)
        case 'makeAdmin':
        case 'removeAdmin':
          return updateUser(row.id, kind === 'makeAdmin' ? { role: 'admin', currentPassword } : { role: 'user' })
        default:
          return updateUser(row.id, { disabled: kind === 'disable' })
      }
    },
    onSuccess: () => setPending(null),
    onSettled: refresh,
  })

  const query = admin ? users : members
  const rows: Row[] = admin
    ? (users.data ?? [])
        .filter((u) => u.kind === kind)
        .map((u) => ({
          id: u.id,
          username: u.username,
          displayName: u.displayName,
          kind: u.kind,
          role: (tree && u.trees.find((tr) => tr.id === tree.id)?.role) || '',
          disabled: u.disabledAt !== null,
          user: u,
        }))
    : (members.data ?? [])
        .filter((m) => m.kind === kind)
        .map((m) => ({
          id: m.userId,
          username: m.username,
          displayName: m.displayName,
          kind: m.kind,
          role: m.role,
          disabled: m.disabled,
        }))

  const actions = (row: Row): MenuAction[] => {
    const out: MenuAction[] = []
    const u = row.user
    const self = row.id === selfId
    if (admin && u) {
      out.push({ label: t('access.rename'), onSelect: () => setDialog({ kind: 'rename', user: u }) })
      if (u.kind === 'person') {
        out.push({ label: t('users.resetPassword'), onSelect: () => setDialog({ kind: 'reset', user: u }) })
      }
      out.push({ label: t('users.tokens'), onSelect: () => setDialog({ kind: 'tokens', user: u }) })
      if (u.kind === 'person') {
        const k = u.role === 'admin' ? 'removeAdmin' : 'makeAdmin'
        out.push({ label: t(`access.${k}`), onSelect: () => setPending({ kind: k, row }) })
      }
      if (!self) {
        const k = row.disabled ? 'enable' : 'disable'
        out.push({ label: t(`users.${k}`), onSelect: () => setPending({ kind: k, row }) })
      }
    }
    if (tree && row.role !== '') {
      out.push({ label: t('access.removeFromTree'), onSelect: () => setPending({ kind: 'remove', row }), danger: true })
    }
    if (admin && !self) {
      out.push({ label: t('common.delete'), onSelect: () => setPending({ kind: 'delete', row }), danger: true })
    }
    return out
  }

  const service = kind === 'service'
  const title = service ? t('users.services') : t('settings.tab_people')
  const intro = service
    ? t('users.servicesIntro')
    : !tree
      ? t('access.introNoTree')
      : admin
        ? t('access.intro', { tree: tree.name })
        : t('access.introOwner', { tree: tree.name })

  return (
    <section aria-labelledby={id} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {title}
        </h2>
        {admin && !service && <Button onClick={() => setDialog({ kind: 'invite' })}>+ {t('access.invite')}</Button>}
        {admin && service && (
          <Button variant="secondary" onClick={() => setDialog({ kind: 'newService' })}>
            + {t('users.newService')}
          </Button>
        )}
        {!admin && !service && tree && (
          <Button variant="secondary" onClick={() => setDialog({ kind: 'addExisting' })}>
            + {t('access.addExisting')}
          </Button>
        )}
      </div>
      <p className="text-slate-700 dark:text-slate-300">{intro}</p>
      {!service && tree && <p className="text-sm text-slate-600 dark:text-slate-400">{t('members.intro')}</p>}
      {setRole.error && (
        <p role="alert" className="font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: setRole.error.message })}
        </p>
      )}
      {query.isPending ? (
        <p role="status">{t('app.loading')}</p>
      ) : query.isError ? (
        <p role="alert">{t('common.loadFailed')}</p>
      ) : rows.length === 0 ? (
        <p className="text-sm text-slate-600 dark:text-slate-400">
          {service ? t('users.noServices') : t('access.nobody')}
        </p>
      ) : (
        <ul
          aria-label={service ? t('users.services') : t('users.people')}
          className="divide-y divide-slate-200 rounded-xl border border-slate-200 bg-surface shadow-sm dark:divide-slate-800 dark:border-slate-800"
        >
          {rows.map((row) => (
            <li key={row.id} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3">
              <div className="min-w-0 flex-1 basis-56">
                <p className="flex flex-wrap items-center gap-2 font-medium">
                  <span>{nameOf(row)}</span>
                  {row.id === selfId && <span className="font-normal">{t('members.you')}</span>}
                  {badges(t, row).map((b) => (
                    <span
                      key={b}
                      className="rounded bg-slate-200 px-1.5 py-0.5 text-sm font-semibold dark:bg-slate-800"
                    >
                      {b}
                    </span>
                  ))}
                </p>
                <p className="text-sm text-slate-600 dark:text-slate-400">{describe(t, row)}</p>
              </div>
              <div className="flex items-center gap-2">
                {tree && (
                  <SelectField
                    label={t('members.roleOf', { name: nameOf(row) })}
                    className="[&>label]:sr-only [&>select]:mt-0"
                    value={row.role}
                    disabled={setRole.isPending}
                    onChange={(e) => {
                      const role = e.target.value as TreeRole | ''
                      if (role === '') setPending({ kind: 'remove', row })
                      else setRole.mutate({ row, role })
                    }}
                  >
                    {treeRoles
                      .filter((r) => r !== 'owner' || row.kind === 'person')
                      .map((r) => (
                        <option key={r} value={r}>
                          {t(`members.role_${r}`)}
                        </option>
                      ))}
                    <option value="">{t('access.noAccess')}</option>
                  </SelectField>
                )}
                <MenuButton label={t('access.actionsFor', { name: nameOf(row) })} actions={actions(row)}>
                  <span aria-hidden="true" className="text-xl leading-none">
                    ⋯
                  </span>
                </MenuButton>
              </div>
            </li>
          ))}
        </ul>
      )}

      {dialog?.kind === 'invite' && <InviteDialog tree={tree} onClose={() => setDialog(null)} onCreated={refresh} />}
      {dialog?.kind === 'addExisting' && tree && (
        <AddExistingDialog
          tree={tree}
          onClose={() => setDialog(null)}
          onAdded={() => {
            setDialog(null)
            refresh()
          }}
        />
      )}
      {dialog?.kind === 'newService' && (
        <NewServiceDialog
          tree={tree}
          onClose={() => setDialog(null)}
          onCreated={(user) => {
            setDialog({ kind: 'tokens', user })
            refresh()
          }}
        />
      )}
      {dialog?.kind === 'rename' && (
        <RenameDialog
          user={dialog.user}
          onClose={() => setDialog(null)}
          onSaved={() => {
            setDialog(null)
            refresh()
          }}
        />
      )}
      {dialog?.kind === 'reset' && (
        <ResetPasswordDialog user={dialog.user} onClose={() => setDialog(null)} onReset={refresh} />
      )}
      {dialog?.kind === 'tokens' && <TokensDialog user={dialog.user} onClose={() => setDialog(null)} />}
      <ConfirmDialog
        open={pending !== null}
        title={pending ? confirmTitle(t, pending) : ''}
        message={pending ? confirmMessage(t, pending, selfId, tree) : ''}
        confirmLabel={pending ? confirmLabel(t, pending.kind) : ''}
        busy={act.isPending}
        error={
          act.error && !fieldsOf(act.error).currentPassword
            ? t('common.saveFailed', { message: act.error.message })
            : null
        }
        onConfirm={() => pending && act.mutate(pending)}
        onClose={() => {
          setPending(null)
          setCurrentPassword('')
          act.reset()
        }}
      >
        {pending?.kind === 'makeAdmin' && (
          <YourPassword
            value={currentPassword}
            onChange={setCurrentPassword}
            error={fieldsOf(act.error).currentPassword}
          />
        )}
      </ConfirmDialog>
    </section>
  )
}

function confirmTitle(t: TFunction, { kind }: Pending) {
  switch (kind) {
    case 'remove':
      return t('members.removeTitle')
    case 'makeAdmin':
    case 'removeAdmin':
      return t(`access.${kind}`)
    default:
      return t(`users.${kind}Title`)
  }
}

function confirmMessage(t: TFunction, { kind, row }: Pending, selfId: number, tree: Tree | null) {
  const name = nameOf(row)
  switch (kind) {
    case 'remove':
      return t('members.removeConfirm', { name, tree: tree?.name ?? '' })
    case 'makeAdmin':
      return t('access.makeAdminConfirm', { name })
    case 'removeAdmin':
      return row.id === selfId ? t('access.removeAdminSelfConfirm') : t('access.removeAdminConfirm', { name })
    default:
      return t(`users.${kind}Confirm`, { name: row.username })
  }
}

function confirmLabel(t: TFunction, kind: PendingKind) {
  switch (kind) {
    case 'remove':
      return t('common.remove')
    case 'delete':
      return t('common.delete')
    case 'makeAdmin':
    case 'removeAdmin':
      return t(`access.${kind}`)
    default:
      return t(`users.${kind}`)
  }
}

function badges(t: TFunction, row: Row): string[] {
  const out: string[] = []
  const u = row.user
  if (u?.role === 'admin') out.push(t('users.role_admin'))
  if (row.disabled) out.push(t('users.status_disabled'))
  if (u?.pendingLink) {
    const kind = u.pendingLink.purpose === 'invite' ? 'invited' : 'resetPending'
    out.push(u.pendingLink.expired ? t(`users.status_${kind}Expired`) : t(`users.status_${kind}`))
  } else if (u?.mustChangePassword) {
    out.push(t('users.status_temporary'))
  }
  return out
}

function describe(t: TFunction, row: Row): string {
  const u = row.user
  return [
    row.username,
    u?.kind === 'person'
      ? u.lastLoginAt
        ? t('users.lastLogin', { date: formatDay(u.lastLoginAt) })
        : t('users.neverSignedIn')
      : null,
  ]
    .filter(Boolean)
    .join(' · ')
}
