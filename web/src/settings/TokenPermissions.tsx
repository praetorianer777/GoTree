import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { ApiTokenPermissions } from '../api/types'
import { Choice } from '../components/Choice'
import { SelectField } from '../components/Field'
import { levelOf, presetOf, presets, scopeAreas, withLevel, writes, type Preset, type ScopeLevel } from './tokenScopes'

type Mode = Preset | 'custom'

/**
 * The permissions of a new API token: a preset, or scopes per area with the private and own-content
 * flags. Without canEdit only reading is offered, as a token never does more than its user.
 */
export function TokenPermissions({
  canEdit,
  value,
  onChange,
  errors,
}: {
  canEdit: boolean
  value: ApiTokenPermissions
  onChange: (p: ApiTokenPermissions) => void
  errors: Record<string, string>
}) {
  const { t } = useTranslation()
  const id = useId()
  const [mode, setMode] = useState<Mode>(() => presetOf(value) ?? 'custom')
  const choose = (m: Mode) => {
    setMode(m)
    if (m !== 'custom') onChange({ ...presets[m], scopes: [...presets[m].scopes] })
  }
  const modes: { value: Mode; label: string; hint: string }[] = [
    { value: 'read', label: t('tokenScopes.preset_read'), hint: t('tokenScopes.presetReadHint') },
    ...(canEdit
      ? [
          { value: 'edit' as const, label: t('tokenScopes.preset_edit'), hint: t('tokenScopes.presetEditHint') },
          {
            value: 'companion' as const,
            label: t('tokenScopes.preset_companion'),
            hint: t('tokenScopes.presetCompanionHint'),
          },
        ]
      : []),
    { value: 'custom', label: t('tokenScopes.custom'), hint: t('tokenScopes.customHint') },
  ]
  const flag = (key: 'private' | 'ownContentOnly', label: string, hint: string, disabled = false) => (
    <div className="flex items-start gap-3">
      <input
        id={`${id}-${key}`}
        type="checkbox"
        checked={value[key]}
        disabled={disabled}
        onChange={(e) => onChange({ ...value, [key]: e.target.checked })}
        aria-describedby={`${id}-${key}-hint`}
        className="mt-1 size-5 shrink-0"
      />
      <div>
        <label htmlFor={`${id}-${key}`} className="block font-medium">
          {label}
        </label>
        <p id={`${id}-${key}-hint`} className="text-sm text-slate-600 dark:text-slate-400">
          {hint}
        </p>
        {errors[key] && <p className="text-sm font-medium text-red-700 dark:text-red-400">{errors[key]}</p>}
      </div>
    </div>
  )

  return (
    <div className="space-y-3">
      <Choice<Mode> legend={t('tokenScopes.legend')} value={mode} onChange={choose} options={modes} />
      {mode === 'custom' && (
        <fieldset className="space-y-3 rounded-lg border border-slate-200 p-3 dark:border-slate-800">
          <legend className="px-1 font-semibold">{t('tokenScopes.areas')}</legend>
          <div className="grid gap-3 sm:grid-cols-2">
            {scopeAreas.map(({ area, levels }) => (
              <SelectField
                key={area}
                label={t(`tokenScopes.area_${area}`)}
                hint={t(`tokenScopes.areaHint_${area}`)}
                value={levelOf(value.scopes, area)}
                onChange={(e) =>
                  onChange({ ...value, scopes: withLevel(value.scopes, area, e.target.value as ScopeLevel) })
                }
              >
                <option value="none">{t('tokenScopes.level_none')}</option>
                {levels
                  .filter((l) => l === 'read' || canEdit)
                  .map((l) => (
                    <option key={l} value={l}>
                      {t(`tokenScopes.level_${l}`)}
                    </option>
                  ))}
              </SelectField>
            ))}
          </div>
          {flag('private', t('tokenScopes.private'), t('tokenScopes.privateHint'))}
          {flag(
            'ownContentOnly',
            t('tokenScopes.ownContentOnly'),
            t('tokenScopes.ownContentOnlyHint'),
            !writes(value.scopes) && !value.ownContentOnly,
          )}
        </fieldset>
      )}
      {errors.scopes && <p className="text-sm font-medium text-red-700 dark:text-red-400">{errors.scopes}</p>}
    </div>
  )
}
