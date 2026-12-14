import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { addMember, listMembers, removeMember, setMemberRole } from '../api/endpoints'
import type { Member, TreeRole } from '../api/types'
import { Button } from '../components/Button'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { SelectField } from '../components/Field'
import { TextField } from '../components/TextField'
import { treeRoles } from './treeRoles'


/** Who belongs to the tree, for its owners and for administrators. */
export function TreeMembers({ treeId, treeName, selfId }: { treeId: number; treeName: string; selfId: number }) {
  const { t } = useTranslation()
  const id = useId()
  const queryClient = useQueryClient()
  const key = ['members', treeId]
  const members = useQuery({ queryKey: key, queryFn: ({ signal }) => listMembers(treeId, signal) })
  const [removing, setRemoving] = useState<Member | null>(null)
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: key })
    void queryClient.invalidateQueries({ queryKey: ['users'] })
    void queryClient.invalidateQueries({ queryKey: ['auth'] })
  }
  const change = useMutation({
    mutationFn: ({ userId, role }: { userId: number; role: TreeRole }) => setMemberRole(treeId, userId, role),
    onSettled: refresh,
  })
  const remove = useMutation({
    mutationFn: (userId: number) => removeMember(treeId, userId),
    onSuccess: () => setRemoving(null),
    onSettled: refresh,
  })

  return (
    <section aria-labelledby={id} className="space-y-3">
      <h2 id={id} className="border-b border-slate-200 pb-2 text-xl font-semibold dark:border-slate-800">
        {t('members.title', { tree: treeName })}
      </h2>
      <p className="text-slate-700 dark:text-slate-300">{t('members.intro')}</p>
      {change.error && (
        <p role="alert" className="font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: change.error.message })}
        </p>
      )}
      {members.isPending ? (
        <p role="status">{t('app.loading')}</p>
      ) : members.isError ? (
        <p role="alert">{t('common.loadFailed')}</p>
      ) : (
        <ul className="divide-y divide-slate-200 rounded-xl border border-slate-200 bg-surface shadow-sm dark:divide-slate-800 dark:border-slate-800">
          {members.data.map((m) => (
            <li key={m.userId} className="flex flex-wrap items-end justify-between gap-3 px-4 py-3">
              <div className="min-w-0">
                <p className="font-medium">
                  {m.displayName || m.username}
                  {m.userId === selfId && <span className="font-normal"> {t('members.you')}</span>}
                </p>
                <p className="text-sm text-slate-600 dark:text-slate-400">
                  {[
                    m.displayName ? m.username : null,
                    m.kind === 'service' ? t('users.kind_service') : null,
                    m.disabled ? t('users.status_disabled') : null,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
              <div className="flex items-end gap-2">
                <SelectField
                  label={t('members.roleOf', { name: m.displayName || m.username })}
                  className="[&>label]:sr-only"
                  value={m.role}
                  disabled={change.isPending}
                  onChange={(e) => change.mutate({ userId: m.userId, role: e.target.value as TreeRole })}
                >
                  {treeRoles
                    .filter((r) => r !== 'owner' || m.kind === 'person')
                    .map((r) => (
                      <option key={r} value={r}>
                        {t(`members.role_${r}`)}
                      </option>
                    ))}
                </SelectField>
                <Button variant="ghost" onClick={() => setRemoving(m)}>
                  {t('common.remove')}
                  <span className="sr-only">: {m.displayName || m.username}</span>
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <AddMember treeId={treeId} onAdded={refresh} />
      <ConfirmDialog
        open={removing !== null}
        title={t('members.removeTitle')}
        message={t('members.removeConfirm', { name: removing?.displayName || removing?.username || '', tree: treeName })}
        confirmLabel={t('common.remove')}
        busy={remove.isPending}
        error={remove.error ? t('common.saveFailed', { message: remove.error.message }) : null}
        onConfirm={() => removing && remove.mutate(removing.userId)}
        onClose={() => {
          setRemoving(null)
          remove.reset()
        }}
      />
    </section>
  )
}

function AddMember({ treeId, onAdded }: { treeId: number; onAdded: () => void }) {
  const { t } = useTranslation()
  const id = useId()
  const [username, setUsername] = useState('')
  const [role, setRole] = useState<TreeRole>('viewer')
  const add = useMutation({
    mutationFn: () => addMember(treeId, username, role),
    onSuccess: () => {
      setUsername('')
      onAdded()
    },
  })
  const fields = add.error instanceof ApiError ? add.error.fields : {}
  const submit = (e: FormEvent) => {
    e.preventDefault()
    add.mutate()
  }
  return (
    <form
      onSubmit={submit}
      noValidate
      aria-labelledby={id}
      className="space-y-3 rounded-xl border border-slate-200 bg-surface p-4 shadow-sm dark:border-slate-800"
    >
      <h3 id={id} className="text-lg font-semibold">
        {t('members.add')}
      </h3>
      <div className="grid gap-3 sm:grid-cols-[1fr_auto] sm:items-start">
        <TextField
          label={t('members.username')}
          hint={t('members.usernameHint')}
          autoComplete="off"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          error={fields.username}
        />
        <SelectField
          label={t('members.role')}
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
      </div>
      {add.error && Object.keys(fields).length === 0 && (
        <p role="alert" className="text-sm font-medium text-red-700 dark:text-red-400">
          {t('common.saveFailed', { message: add.error.message })}
        </p>
      )}
      <Button type="submit" variant="secondary" busy={add.isPending}>
        {t('members.addButton')}
      </Button>
    </form>
  )
}
