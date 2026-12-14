import type { TFunction } from 'i18next'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import {
  createServiceToken,
  createUser,
  deleteUser,
  listServiceTokens,
  listUsers,
  resetUserPassword,
  revokeServiceToken,
  updateUser,
} from '../api/endpoints'
import type { AccountLink, ApiToken, ApiTokenPermissions, ResetResult, TreeRole, UserKind, UserSummary } from '../api/types'
import { Button } from '../components/Button'
import { Choice } from '../components/Choice'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { Dialog } from '../components/Dialog'
import { SelectField } from '../components/Field'
import { Form } from '../components/Form'
import { TextField } from '../components/TextField'
import { formatDay } from '../lib/format'
import { CreatedToken } from './ApiTokens'
import { TokenPermissions } from './TokenPermissions'
import { describeScopes, describeUse, presets } from './tokenScopes'
import { treeRoles } from './treeRoles'

interface Tree {
  id: number
  name: string
}

type Pending = { kind: 'disable' | 'enable' | 'delete'; user: UserSummary }

const fieldsOf = (err: unknown) => (err instanceof ApiError ? err.fields : {})
const failure = (t: TFunction, err: Error | null) =>
  err && Object.keys(fieldsOf(err)).length === 0 ? t('common.saveFailed', { message: err.message }) : null

/**
 * Account management for instance administrators: people and service
 * accounts, their passwords, links and tokens.
 */
export function UsersAdmin({ selfId, tree }: { selfId: number; tree: Tree | null }) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const users = useQuery({ queryKey: ['users'], queryFn: ({ signal }) => listUsers(signal) })
  const [creating, setCreating] = useState<UserKind | null>(null)
  const [editing, setEditing] = useState<UserSummary | null>(null)
  const [resetting, setResetting] = useState<UserSummary | null>(null)
  const [tokensOf, setTokensOf] = useState<UserSummary | null>(null)
  const [pending, setPending] = useState<Pending | null>(null)
  const [link, setLink] = useState<{ link: AccountLink; user: UserSummary } | null>(null)
  const [revokedOnReset, setRevokedOnReset] = useState<number | null>(null)
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['users'] })
    void queryClient.invalidateQueries({ queryKey: ['members'] })
  }
  const act = useMutation({
    mutationFn: async ({ kind, user }: Pending) => {
      if (kind === 'delete') await deleteUser(user.id)
      else await updateUser(user.id, { disabled: kind === 'disable' })
    },
    onSuccess: () => setPending(null),
    onSettled: refresh,
  })

  const people = users.data?.filter((u) => u.kind === 'person') ?? []
  const services = users.data?.filter((u) => u.kind === 'service') ?? []
  const actions = (u: UserSummary) => (
    <div className="flex flex-wrap gap-1">
      <Button variant="ghost" onClick={() => setEditing(u)}>
        {t('common.edit')}
        <span className="sr-only">: {u.username}</span>
      </Button>
      {u.kind === 'person' && (
        <Button variant="ghost" onClick={() => setResetting(u)}>
          {t('users.resetPassword')}
          <span className="sr-only">: {u.username}</span>
        </Button>
      )}
      <Button variant="ghost" onClick={() => setTokensOf(u)}>
        {t('users.tokens')}
        <span className="sr-only">: {u.username}</span>
      </Button>
      {u.id !== selfId && (
        <>
          <Button variant="ghost" onClick={() => setPending({ kind: u.disabledAt ? 'enable' : 'disable', user: u })}>
            {u.disabledAt ? t('users.enable') : t('users.disable')}
            <span className="sr-only">: {u.username}</span>
          </Button>
          <Button variant="ghost" onClick={() => setPending({ kind: 'delete', user: u })}>
            {t('common.delete')}
            <span className="sr-only">: {u.username}</span>
          </Button>
        </>
      )}
    </div>
  )

  return (
    <section aria-labelledby={id} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-2 dark:border-slate-800">
        <h2 id={id} className="text-xl font-semibold">
          {t('users.title')}
        </h2>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" onClick={() => setCreating('person')}>
            + {t('users.newPerson')}
          </Button>
          <Button variant="secondary" onClick={() => setCreating('service')}>
            + {t('users.newService')}
          </Button>
        </div>
      </div>
      <p className="text-slate-700 dark:text-slate-300">{t('users.intro')}</p>
      <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
        {revokedOnReset !== null ? t('users.resetDone', { count: revokedOnReset }) : ''}
      </p>
      {link && <LinkResult link={link.link} user={link.user} onDone={() => setLink(null)} />}
      {users.isPending ? (
        <p role="status">{t('app.loading')}</p>
      ) : users.isError ? (
        <p role="alert">{t('common.loadFailed')}</p>
      ) : (
        <>
          <UserList title={t('users.people')} users={people} selfId={selfId} actions={actions} />
          <UserList
            title={t('users.services')}
            intro={t('users.servicesIntro')}
            empty={t('users.noServices')}
            users={services}
            selfId={selfId}
            actions={actions}
          />
        </>
      )}

      {creating && (
        <CreateUserDialog
          kind={creating}
          tree={tree}
          onClose={() => setCreating(null)}
          onCreated={(user, newLink) => {
            setCreating(null)
            if (newLink) setLink({ link: newLink, user })
            if (user.kind === 'service') setTokensOf(user)
            refresh()
          }}
        />
      )}
      {editing && (
        <EditUserDialog
          user={editing}
          self={editing.id === selfId}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            refresh()
            void queryClient.invalidateQueries({ queryKey: ['auth'] })
          }}
        />
      )}
      {resetting && (
        <ResetPasswordDialog
          user={resetting}
          onClose={() => setResetting(null)}
          onDone={(out) => {
            setResetting(null)
            setRevokedOnReset(out.revokedTokens)
            if (out.link) setLink({ link: out.link, user: resetting })
            refresh()
          }}
        />
      )}
      {tokensOf && <TokensDialog user={tokensOf} onClose={() => setTokensOf(null)} />}
      <ConfirmDialog
        open={pending !== null}
        title={pending ? t(`users.${pending.kind}Title`) : ''}
        message={pending ? t(`users.${pending.kind}Confirm`, { name: pending.user.username }) : ''}
        confirmLabel={pending ? (pending.kind === 'delete' ? t('common.delete') : t(`users.${pending.kind}`)) : ''}
        busy={act.isPending}
        error={act.error ? t('common.saveFailed', { message: act.error.message }) : null}
        onConfirm={() => pending && act.mutate(pending)}
        onClose={() => {
          setPending(null)
          act.reset()
        }}
      />
    </section>
  )
}

function UserList({
  title,
  intro,
  empty,
  users,
  selfId,
  actions,
}: {
  title: string
  intro?: string
  empty?: string
  users: UserSummary[]
  selfId: number
  actions: (u: UserSummary) => ReactNode
}) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="space-y-2">
      <h3 id={id} className="text-lg font-semibold">
        {title}
      </h3>
      {intro && <p className="text-sm text-slate-600 dark:text-slate-400">{intro}</p>}
      {users.length === 0 ? (
        <p className="text-sm text-slate-600 dark:text-slate-400">{empty}</p>
      ) : (
        <ul
          aria-labelledby={id}
          className="divide-y divide-slate-200 rounded-xl border border-slate-200 bg-surface shadow-sm dark:divide-slate-800 dark:border-slate-800"
        >
          {users.map((u) => (
            <li key={u.id} className="space-y-1 px-4 py-3">
              <p className="flex flex-wrap items-center gap-2 font-medium">
                <span>{u.displayName || u.username}</span>
                {u.id === selfId && <span className="font-normal">{t('members.you')}</span>}
                {badges(t, u).map((b) => (
                  <span key={b} className="rounded bg-slate-200 px-1.5 py-0.5 text-sm font-semibold dark:bg-slate-800">
                    {b}
                  </span>
                ))}
              </p>
              <p className="text-sm text-slate-600 dark:text-slate-400">{describe(t, u)}</p>
              <p className="text-sm text-slate-600 dark:text-slate-400">
                {u.trees.length === 0
                  ? t('users.noTrees')
                  : u.trees
                      .map((tr) => t('users.treeRole', { tree: tr.name, role: t(`members.role_${tr.role}`) }))
                      .join(', ')}
              </p>
              {actions(u)}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function badges(t: TFunction, u: UserSummary): string[] {
  const out: string[] = []
  if (u.role === 'admin') out.push(t('users.role_admin'))
  if (u.disabledAt) out.push(t('users.status_disabled'))
  if (u.pendingLink) {
    const kind = u.pendingLink.purpose === 'invite' ? 'invited' : 'resetPending'
    out.push(u.pendingLink.expired ? t(`users.status_${kind}Expired`) : t(`users.status_${kind}`))
  } else if (u.mustChangePassword) {
    out.push(t('users.status_temporary'))
  }
  return out
}

function describe(t: TFunction, u: UserSummary): string {
  return [
    u.username,
    t('users.created', { date: formatDay(u.createdAt) }),
    u.kind === 'person'
      ? u.lastLoginAt
        ? t('users.lastLogin', { date: formatDay(u.lastLoginAt) })
        : t('users.neverSignedIn')
      : null,
  ]
    .filter(Boolean)
    .join(' · ')
}

/** The link to pass on, once: GoTree keeps only its fingerprint. */
function LinkResult({ link, user, onDone }: { link: AccountLink; user: UserSummary; onDone: () => void }) {
  const { t } = useTranslation()
  const id = useId()
  const [copied, setCopied] = useState(false)
  const url = `${window.location.origin}/set-password/${link.token}`
  return (
    <section aria-labelledby={id} className="space-y-3 rounded-xl border-2 border-brand-500 p-4">
      <h3 id={id} className="text-lg font-semibold">
        {t(link.purpose === 'invite' ? 'users.inviteReady' : 'users.resetReady', { name: user.username })}
      </h3>
      <p>{t('users.linkHint', { date: formatDay(link.expiresAt) })}</p>
      <label htmlFor={`${id}-link`} className="sr-only">
        {t('users.link')}
      </label>
      <input
        id={`${id}-link`}
        readOnly
        value={url}
        onFocus={(e) => e.target.select()}
        className="block min-h-control w-full rounded-lg border border-slate-500 bg-white px-3 font-mono text-sm dark:border-slate-500 dark:bg-slate-900"
      />
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => void navigator.clipboard?.writeText(url).then(() => setCopied(true))}>
          {t('users.copyLink')}
        </Button>
        <Button variant="secondary" onClick={onDone}>
          {t('apiTokens.done')}
        </Button>
      </div>
      <p role="status" className="text-sm font-medium text-green-800 dark:text-green-300">
        {copied ? t('apiTokens.copied') : ''}
      </p>
    </section>
  )
}

function CreateUserDialog({
  kind,
  tree,
  onClose,
  onCreated,
}: {
  kind: UserKind
  tree: Tree | null
  onClose: () => void
  onCreated: (user: UserSummary, link?: AccountLink) => void
}) {
  const { t } = useTranslation()
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [admin, setAdmin] = useState(false)
  const [how, setHow] = useState<'invite' | 'password'>('invite')
  const [password, setPassword] = useState('')
  const [treeRole, setTreeRole] = useState<TreeRole | ''>(kind === 'service' ? 'viewer' : 'editor')
  const service = kind === 'service'
  const create = useMutation({
    mutationFn: () =>
      createUser({
        username,
        displayName,
        kind,
        role: admin && !service ? 'admin' : 'user',
        password: !service && how === 'password' ? password : '',
        invite: !service && how === 'invite',
        treeRole: tree ? treeRole : '',
      }),
    onSuccess: (out) => onCreated(out.user, out.link),
  })
  const fields = fieldsOf(create.error)
  return (
    <Dialog open onClose={onClose} title={service ? t('users.newService') : t('users.newPerson')}>
      <Form
        onSubmit={() => create.mutate()}
        onCancel={onClose}
        submitLabel={t('users.create')}
        busy={create.isPending}
        error={failure(t, create.error)}
      >
        {service && <p className="text-slate-700 dark:text-slate-300">{t('users.serviceHint')}</p>}
        <TextField
          label={t('auth.username')}
          hint={t('users.usernameHint')}
          autoComplete="off"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={fields.username}
        />
        <TextField
          label={service ? t('users.serviceName') : t('myAccount.displayName')}
          hint={service ? t('users.serviceNameHint') : undefined}
          autoComplete="off"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
          error={fields.displayName}
        />
        {!service && (
          <>
            <Choice<'invite' | 'password'>
              legend={t('users.passwordHow')}
              value={how}
              onChange={setHow}
              options={[
                { value: 'invite', label: t('users.howInvite'), hint: t('users.howInviteHint') },
                { value: 'password', label: t('users.howPassword'), hint: t('users.howPasswordHint') },
              ]}
            />
            {how === 'password' && (
              <TextField
                label={t('users.temporaryPassword')}
                hint={t('auth.passwordHint')}
                type="text"
                autoComplete="off"
                spellCheck={false}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                error={fields.password}
              />
            )}
            {how === 'invite' && fields.password && (
              <p className="text-sm font-medium text-red-700 dark:text-red-400">{fields.password}</p>
            )}
          </>
        )}
        {tree && (
          <SelectField
            label={t('users.accessTo', { tree: tree.name })}
            value={treeRole}
            onChange={(e) => setTreeRole(e.target.value as TreeRole | '')}
            error={fields.treeRole}
          >
            <option value="">{t('users.noAccess')}</option>
            {treeRoles
              .filter((r) => r !== 'owner' || !service)
              .map((r) => (
                <option key={r} value={r}>
                  {t(`members.role_${r}`)}
                </option>
              ))}
          </SelectField>
        )}
        {!service && (
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              className="mt-1 size-5"
              checked={admin}
              onChange={(e) => setAdmin(e.target.checked)}
            />
            <span>
              {t('users.makeAdmin')}
              <span className="block text-sm text-slate-600 dark:text-slate-400">{t('users.makeAdminHint')}</span>
            </span>
          </label>
        )}
      </Form>
    </Dialog>
  )
}

function EditUserDialog({
  user,
  self,
  onClose,
  onSaved,
}: {
  user: UserSummary
  self: boolean
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const [displayName, setDisplayName] = useState(user.displayName)
  const [admin, setAdmin] = useState(user.role === 'admin')
  const save = useMutation({
    mutationFn: () =>
      updateUser(user.id, {
        displayName,
        ...(user.kind === 'person' ? { role: admin ? ('admin' as const) : ('user' as const) } : {}),
      }),
    onSuccess: onSaved,
  })
  const fields = fieldsOf(save.error)
  return (
    <Dialog open onClose={onClose} title={t('users.editTitle', { name: user.username })}>
      <Form
        onSubmit={() => save.mutate()}
        onCancel={onClose}
        submitLabel={t('common.save')}
        busy={save.isPending}
        error={failure(t, save.error)}
      >
        <TextField
          label={user.kind === 'service' ? t('users.serviceName') : t('myAccount.displayName')}
          autoComplete="off"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
          error={fields.displayName}
        />
        {user.kind === 'person' && (
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              className="mt-1 size-5"
              checked={admin}
              onChange={(e) => setAdmin(e.target.checked)}
            />
            <span>
              {t('users.makeAdmin')}
              <span className="block text-sm text-slate-600 dark:text-slate-400">
                {self ? t('users.selfAdminHint') : t('users.makeAdminHint')}
              </span>
            </span>
          </label>
        )}
        {fields.role && <p className="text-sm font-medium text-red-700 dark:text-red-400">{fields.role}</p>}
      </Form>
    </Dialog>
  )
}

function ResetPasswordDialog({
  user,
  onClose,
  onDone,
}: {
  user: UserSummary
  onClose: () => void
  onDone: (out: ResetResult) => void
}) {
  const { t } = useTranslation()
  const [how, setHow] = useState<'link' | 'password'>('link')
  const [password, setPassword] = useState('')
  const reset = useMutation({
    mutationFn: () => resetUserPassword(user.id, how === 'link' ? { link: true } : { password }),
    onSuccess: onDone,
  })
  const fields = fieldsOf(reset.error)
  return (
    <Dialog open onClose={onClose} title={t('users.resetTitle', { name: user.username })}>
      <Form
        onSubmit={() => reset.mutate()}
        onCancel={onClose}
        submitLabel={t('users.resetPassword')}
        busy={reset.isPending}
        error={failure(t, reset.error)}
      >
        <p className="text-slate-700 dark:text-slate-300">{t('users.resetIntro')}</p>
        <Choice<'link' | 'password'>
          legend={t('users.passwordHow')}
          value={how}
          onChange={setHow}
          options={[
            { value: 'link', label: t('users.howLink'), hint: t('users.howLinkHint') },
            { value: 'password', label: t('users.howPassword'), hint: t('users.howPasswordHint') },
          ]}
        />
        {how === 'password' && (
          <TextField
            label={t('users.temporaryPassword')}
            hint={t('auth.passwordHint')}
            type="text"
            autoComplete="off"
            spellCheck={false}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            error={fields.password}
          />
        )}
      </Form>
    </Dialog>
  )
}

/**
 * A user's API tokens in all trees. Administrators create them for service
 * accounts; people create their own, and administrators can only revoke them.
 */
function TokensDialog({ user, onClose }: { user: UserSummary; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const key = ['service-tokens', user.id]
  const tokens = useQuery({ queryKey: key, queryFn: ({ signal }) => listServiceTokens(user.id, signal) })
  const [created, setCreated] = useState<ApiToken | null>(null)
  const [name, setName] = useState('')
  const [permissions, setPermissions] = useState<ApiTokenPermissions>(presets.read)
  const [expiresOn, setExpiresOn] = useState('')
  const [treeId, setTreeId] = useState(user.trees[0]?.id ?? 0)
  const create = useMutation({
    mutationFn: () => createServiceToken(user.id, { name, ...permissions, expiresOn, treeId }),
    onSuccess: (tok) => {
      setCreated(tok)
      setName('')
      void queryClient.invalidateQueries({ queryKey: key })
    },
  })
  const revoke = useMutation({
    mutationFn: (tokenId: number) => revokeServiceToken(user.id, tokenId),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: key }),
  })
  const fields = fieldsOf(create.error)
  const treeRole = user.trees.find((tr) => tr.id === treeId)?.role
  const label = user.displayName || user.username
  const person = user.kind === 'person'
  return (
    <Dialog open onClose={onClose} wide title={t('users.tokensTitle', { name: label })}>
      <div className="space-y-4">
        <p className="text-slate-700 dark:text-slate-300">
          {person ? t('users.personTokensIntro', { name: label }) : t('users.tokensIntro')}
        </p>
        {person && tokens.data?.length === 0 && <p role="status">{t('users.noTokens')}</p>}
        {created?.token && <CreatedToken token={created} onDone={() => setCreated(null)} />}
        {tokens.data && tokens.data.length > 0 && (
          <ul className="divide-y divide-slate-200 rounded-xl border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
            {tokens.data.map((tok) => (
              <li key={tok.id} className="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
                <div className="min-w-0">
                  <p className="font-medium">
                    {tok.name}
                    {tok.revokedAt && (
                      <span className="ml-2 rounded bg-slate-200 px-1.5 py-0.5 text-sm font-semibold dark:bg-slate-800">
                        {t('apiTokens.revoked')}
                      </span>
                    )}
                  </p>
                  <p className="text-sm">{describeScopes(t, tok)}</p>
                  <p className="text-sm text-slate-600 dark:text-slate-400">
                    {[tok.treeName, describeUse(t, tok)].join(' · ')}
                  </p>
                </div>
                {!tok.revokedAt && (
                  <Button variant="ghost" busy={revoke.isPending} onClick={() => revoke.mutate(tok.id)}>
                    {t('apiTokens.revoke')}
                    <span className="sr-only">: {tok.name}</span>
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
        {person ? (
          <div className="flex justify-end">
            <Button variant="secondary" onClick={onClose}>
              {t('apiTokens.done')}
            </Button>
          </div>
        ) : user.trees.length === 0 ? (
          <p role="status" className="font-medium">
            {t('users.tokensNeedTree')}
          </p>
        ) : (
          <Form
            onSubmit={() => create.mutate()}
            onCancel={onClose}
            submitLabel={t('apiTokens.create')}
            busy={create.isPending}
            error={failure(t, create.error)}
          >
            <h3 className="text-lg font-semibold">{t('apiTokens.new')}</h3>
            <TextField
              label={t('apiTokens.name')}
              hint={t('users.tokenNameHint')}
              value={name}
              onChange={(e) => setName(e.target.value)}
              error={fields.name}
            />
            <SelectField
              label={t('users.tokenTree')}
              value={treeId}
              onChange={(e) => {
                setTreeId(Number(e.target.value))
                setPermissions(presets.read)
              }}
              error={fields.treeId}
            >
              {user.trees.map((tr) => (
                <option key={tr.id} value={tr.id}>
                  {t('users.treeRole', { tree: tr.name, role: t(`members.role_${tr.role}`) })}
                </option>
              ))}
            </SelectField>
            <TokenPermissions
              key={treeRole}
              canEdit={treeRole === 'editor' || treeRole === 'owner'}
              value={permissions}
              onChange={setPermissions}
              errors={fields}
            />
            <TextField
              type="date"
              label={t('apiTokens.expiresOn')}
              hint={t('apiTokens.expiresOnHint')}
              value={expiresOn}
              onChange={(e) => setExpiresOn(e.target.value)}
              error={fields.expiresOn}
            />
          </Form>
        )}
      </div>
    </Dialog>
  )
}
