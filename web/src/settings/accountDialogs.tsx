import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  addMember,
  createServiceToken,
  createUser,
  listServiceTokens,
  resetUserPassword,
  revokeServiceToken,
  updateUser,
} from '../api/endpoints'
import type { AccountLink, ApiToken, ApiTokenPermissions, TreeRole, UserSummary } from '../api/types'
import { ActionError } from '../components/ActionError'
import { Button } from '../components/Button'
import { Choice } from '../components/Choice'
import { Dialog } from '../components/Dialog'
import { SelectField } from '../components/Field'
import { Form } from '../components/Form'
import { TextField } from '../components/TextField'
import { formatDay } from '../lib/format'
import { CreatedToken } from './ApiTokens'
import { TokenPermissions } from './TokenPermissions'
import { describeScopes, describeUse, presets } from './tokenScopes'
import { failure, fieldsOf, nameOf, suggestPassword, suggestUsername, type Tree } from './accountHelpers'
import { treeRoles } from './treeRoles'

/**
 * A link or temporary password shown once: GoTree keeps only a fingerprint
 * of a link and only the hash of a password.
 */
export function OneTimeSecret({
  name,
  link,
  password,
  onDone,
}: {
  name: string
  link?: AccountLink
  password?: string
  onDone: () => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const [copied, setCopied] = useState(false)
  const value = link ? `${window.location.origin}/set-password/${link.token}` : (password ?? '')
  const title = link
    ? t(link.purpose === 'invite' ? 'users.inviteReady' : 'users.resetReady', { name })
    : t('access.passwordReady', { name })
  return (
    <section aria-labelledby={id} className="space-y-3 rounded-xl border-2 border-brand-500 p-4">
      <h3 id={id} className="text-lg font-semibold">
        {title}
      </h3>
      <p>{link ? t('users.linkHint', { date: formatDay(link.expiresAt) }) : t('access.passwordHint')}</p>
      <label htmlFor={`${id}-value`} className="sr-only">
        {link ? t('users.link') : t('users.temporaryPassword')}
      </label>
      <input
        id={`${id}-value`}
        readOnly
        value={value}
        onFocus={(e) => e.target.select()}
        className="block min-h-control w-full rounded-lg border border-slate-500 bg-white px-3 font-mono text-sm dark:border-slate-500 dark:bg-slate-900"
      />
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => void navigator.clipboard?.writeText(value).then(() => setCopied(true))}>
          {link ? t('users.copyLink') : t('access.copyPassword')}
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

function RoleSelect({
  label,
  value,
  onChange,
  error,
  service,
}: {
  label: string
  value: TreeRole | ''
  onChange: (role: TreeRole | '') => void
  error?: string
  service?: boolean
}) {
  const { t } = useTranslation()
  return (
    <SelectField label={label} value={value} onChange={(e) => onChange(e.target.value as TreeRole | '')} error={error}>
      {treeRoles
        .filter((r) => r !== 'owner' || !service)
        .map((r) => (
          <option key={r} value={r}>
            {t(`members.role_${r}`)}
          </option>
        ))}
      <option value="">{t('access.noAccess')}</option>
    </SelectField>
  )
}

function AdminCheckbox({
  checked,
  onChange,
  hint,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  hint: string
}) {
  const { t } = useTranslation()
  return (
    <label className="flex items-start gap-3">
      <input type="checkbox" className="mt-1 size-5" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {t('users.makeAdmin')}
        <span className="block text-sm text-slate-600 dark:text-slate-400">{hint}</span>
      </span>
    </label>
  )
}

/**
 * Creates a person's account and their place in the tree in one step, then
 * shows the invitation link or the temporary password once.
 */
export function InviteDialog({
  tree,
  onClose,
  onCreated,
}: {
  tree: Tree | null
  onClose: () => void
  onCreated: () => void
}) {
  const { t } = useTranslation()
  const [displayName, setDisplayName] = useState('')
  const [username, setUsername] = useState('')
  const [usernameTouched, setUsernameTouched] = useState(false)
  const [treeRole, setTreeRole] = useState<TreeRole | ''>(tree ? 'editor' : '')
  const [how, setHow] = useState<'invite' | 'password'>('invite')
  const [password, setPassword] = useState(suggestPassword)
  const [admin, setAdmin] = useState(false)
  const [currentPassword, setCurrentPassword] = useState('')
  const create = useMutation({
    mutationFn: () =>
      createUser({
        username,
        displayName,
        kind: 'person',
        role: admin ? 'admin' : 'user',
        password: how === 'password' ? password : '',
        invite: how === 'invite',
        treeRole: tree ? treeRole : '',
        ...(admin ? { currentPassword } : {}),
      }),
    onSuccess: onCreated,
  })
  const fields = fieldsOf(create.error)
  return (
    <Dialog open onClose={onClose} title={t('access.invite')}>
      {create.data ? (
        <OneTimeSecret
          name={nameOf(create.data.user)}
          link={create.data.link}
          password={create.data.link ? undefined : password}
          onDone={onClose}
        />
      ) : (
        <Form
          onSubmit={() => create.mutate()}
          onCancel={onClose}
          submitLabel={how === 'invite' ? t('access.createInvite') : t('access.createAccount')}
          busy={create.isPending}
          error={failure(t, create.error)}
        >
          <TextField
            label={t('myAccount.displayName')}
            hint={t('access.displayNameHint')}
            autoComplete="off"
            value={displayName}
            onChange={(e) => {
              setDisplayName(e.target.value)
              if (!usernameTouched) setUsername(suggestUsername(e.target.value))
            }}
            error={fields.displayName}
          />
          <TextField
            label={t('auth.username')}
            hint={t('users.usernameHint')}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            value={username}
            onChange={(e) => {
              setUsername(e.target.value)
              setUsernameTouched(true)
            }}
            error={fields.username}
          />
          {tree && (
            <RoleSelect
              label={t('access.roleIn', { tree: tree.name })}
              value={treeRole}
              onChange={setTreeRole}
              error={fields.treeRole}
            />
          )}
          <Choice<'invite' | 'password'>
            legend={t('access.howSignIn')}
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
          <AdminCheckbox checked={admin} onChange={setAdmin} hint={t('users.makeAdminHint')} />
          {admin && (
            <YourPassword value={currentPassword} onChange={setCurrentPassword} error={fields.currentPassword} />
          )}
        </Form>
      )}
    </Dialog>
  )
}

/** For tree owners who are not administrators: they cannot create accounts, only add existing ones. */
export function AddExistingDialog({
  tree,
  onClose,
  onAdded,
}: {
  tree: Tree
  onClose: () => void
  onAdded: () => void
}) {
  const { t } = useTranslation()
  const [username, setUsername] = useState('')
  const [role, setRole] = useState<TreeRole>('viewer')
  const add = useMutation({
    mutationFn: () => addMember(tree.id, username, role),
    onSuccess: onAdded,
  })
  const fields = fieldsOf(add.error)
  return (
    <Dialog open onClose={onClose} title={t('access.addExisting')}>
      <Form
        onSubmit={() => add.mutate()}
        onCancel={onClose}
        submitLabel={t('members.addButton')}
        busy={add.isPending}
        error={failure(t, add.error)}
      >
        <TextField
          label={t('members.username')}
          hint={t('members.usernameHint')}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={fields.username}
        />
        <SelectField
          label={t('access.roleIn', { tree: tree.name })}
          value={role}
          onChange={(e) => setRole(e.target.value as TreeRole)}
          error={fields.role}
        >
          {treeRoles.map((r) => (
            <option key={r} value={r}>
              {t(`members.role_${r}`)}
            </option>
          ))}
        </SelectField>
      </Form>
    </Dialog>
  )
}

/** A new service account; its tokens are made right after. */
export function NewServiceDialog({
  tree,
  onClose,
  onCreated,
}: {
  tree: Tree | null
  onClose: () => void
  onCreated: (user: UserSummary) => void
}) {
  const { t } = useTranslation()
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [treeRole, setTreeRole] = useState<TreeRole | ''>(tree ? 'viewer' : '')
  const create = useMutation({
    mutationFn: () =>
      createUser({
        username,
        displayName,
        kind: 'service',
        role: 'user',
        password: '',
        invite: false,
        treeRole: tree ? treeRole : '',
      }),
    onSuccess: (out) => onCreated(out.user),
  })
  const fields = fieldsOf(create.error)
  return (
    <Dialog open onClose={onClose} title={t('users.newService')}>
      <Form
        onSubmit={() => create.mutate()}
        onCancel={onClose}
        submitLabel={t('users.create')}
        busy={create.isPending}
        error={failure(t, create.error)}
      >
        <p className="text-slate-700 dark:text-slate-300">{t('users.serviceHint')}</p>
        <TextField
          label={t('users.serviceName')}
          hint={t('users.serviceNameHint')}
          autoComplete="off"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
          error={fields.displayName}
        />
        <TextField
          label={t('auth.username')}
          hint={t('users.usernameHint')}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={fields.username}
        />
        {tree && (
          <RoleSelect
            label={t('access.roleIn', { tree: tree.name })}
            value={treeRole}
            onChange={setTreeRole}
            error={fields.treeRole}
            service
          />
        )}
      </Form>
    </Dialog>
  )
}

export function RenameDialog({
  user,
  onClose,
  onSaved,
}: {
  user: UserSummary
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const [displayName, setDisplayName] = useState(user.displayName)
  const save = useMutation({ mutationFn: () => updateUser(user.id, { displayName }), onSuccess: onSaved })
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
      </Form>
    </Dialog>
  )
}

/** Resets a person's password with a link or a temporary password and shows it once. */
export function ResetPasswordDialog({
  user,
  onClose,
  onReset,
}: {
  user: UserSummary
  onClose: () => void
  onReset: () => void
}) {
  const { t } = useTranslation()
  const [how, setHow] = useState<'link' | 'password'>('link')
  const [password, setPassword] = useState(suggestPassword)
  const reset = useMutation({
    mutationFn: () => resetUserPassword(user.id, how === 'link' ? { link: true } : { password }),
    onSuccess: onReset,
  })
  const fields = fieldsOf(reset.error)
  return (
    <Dialog open onClose={onClose} title={t('users.resetTitle', { name: user.username })}>
      {reset.data ? (
        <div className="space-y-3">
          <p role="status" className="font-medium text-green-800 dark:text-green-300">
            {t('users.resetDone', { count: reset.data.revokedTokens })}
          </p>
          {reset.data.shareLinks + reset.data.calendarFeeds > 0 && (
            <p>
              {t('users.resetLeavesSharing', {
                links: t('users.shareLinkCount', { count: reset.data.shareLinks }),
                feeds: t('users.calendarFeedCount', { count: reset.data.calendarFeeds }),
              })}
            </p>
          )}
          <OneTimeSecret
            name={nameOf(user)}
            link={reset.data.link}
            password={reset.data.link ? undefined : password}
            onDone={onClose}
          />
        </div>
      ) : (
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
      )}
    </Dialog>
  )
}

/**
 * A user's API tokens in all trees. Administrators create them for service
 * accounts; people create their own, and administrators can only revoke them.
 */
export function TokensDialog({ user, onClose }: { user: UserSummary; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const key = ['service-tokens', user.id]
  const tokens = useQuery({ queryKey: key, queryFn: ({ signal }) => listServiceTokens(user.id, signal) })
  const [created, setCreated] = useState<ApiToken | null>(null)
  const [name, setName] = useState('')
  const [permissions, setPermissions] = useState<ApiTokenPermissions>(presets.read)
  const [expiresOn, setExpiresOn] = useState('')
  const [treeId, setTreeId] = useState(user.trees[0]?.id ?? 0)
  const [currentPassword, setCurrentPassword] = useState('')
  const create = useMutation({
    mutationFn: () => createServiceToken(user.id, { name, ...permissions, expiresOn, treeId, currentPassword }),
    onSuccess: (tok) => {
      setCreated(tok)
      setName('')
      setCurrentPassword('')
      void queryClient.invalidateQueries({ queryKey: key })
    },
  })
  const revoke = useMutation({
    mutationFn: (tokenId: number) => revokeServiceToken(user.id, tokenId),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: key }),
  })
  const fields = fieldsOf(create.error)
  const treeRole = user.trees.find((tr) => tr.id === treeId)?.role
  const label = nameOf(user)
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
        <ActionError errors={[revoke.error]} />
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
            <YourPassword value={currentPassword} onChange={setCurrentPassword} error={fields.currentPassword} />
          </Form>
        )}
      </div>
    </Dialog>
  )
}

/** The signed-in admin's own password, asked again before a step that grants lasting power. */
export function YourPassword({
  value,
  onChange,
  error,
}: {
  value: string
  onChange: (value: string) => void
  error?: string
}) {
  const { t } = useTranslation()
  return (
    <TextField
      type="password"
      autoComplete="current-password"
      label={t('apiTokens.password')}
      hint={t('users.yourPasswordHint')}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      error={error}
    />
  )
}
