import { useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useParams } from 'react-router'
import { getChecks } from '../api/endpoints'
import type { CheckRule } from '../api/types'
import { Page } from '../components/Page'
import { PageHeading } from '../components/PageHeading'
import { TabNav } from '../components/TabNav'
import { DateNormalizer } from '../quality/DateNormalizer'
import { FindingList } from '../quality/FindingList'
import { MissingInfo } from '../quality/MissingInfo'

/** Data quality in tabs: /quality for problems and dates, /quality/missing for missing information. */
export function QualityPage() {
  const { t } = useTranslation()
  const { tab } = useParams()
  if (tab !== undefined && tab !== 'missing') return <Navigate to="/quality" replace />
  const current = tab === 'missing' ? 'missing' : 'problems'
  const label = t(`quality.tab_${current}`)

  return (
    <Page width="text" className="space-y-6">
      <PageHeading title={`${label} · ${t('nav.quality')}`}>{t('nav.quality')}</PageHeading>
      <TabNav
        label={t('quality.sections')}
        tabs={[
          { to: '/quality', label: t('quality.tab_problems'), end: true },
          { to: '/quality/missing', label: t('quality.tab_missing') },
        ]}
      />
      {current === 'problems' ? <Problems /> : <MissingInfo />}
    </Page>
  )
}

function Problems() {
  const { t } = useTranslation()
  const findingsId = useId()
  const datesId = useId()
  const [rule, setRule] = useState<CheckRule | ''>('')
  const checks = useQuery({ queryKey: ['checks', 'all'], queryFn: ({ signal }) => getChecks(null, signal) })
  const findings = checks.data?.findings ?? []
  const rules = [...new Set(findings.map((f) => f.rule))]
  const shown = rule ? findings.filter((f) => f.rule === rule) : findings

  return (
    <div className="space-y-8">
      <p className="text-slate-700 dark:text-slate-300">{t('quality.intro')}</p>

      <section aria-labelledby={findingsId} className="space-y-3">
        <h2 id={findingsId} className="text-xl font-semibold">
          {t('quality.findings')}
        </h2>
        <p role="status" className="text-sm text-slate-600 dark:text-slate-400">
          {checks.isPending
            ? t('app.loading')
            : checks.isError
              ? t('common.loadFailed')
              : findings.length === 0
                ? t('quality.noFindings')
                : t('quality.findingCount', { count: findings.length })}
        </p>
        {rules.length > 1 && (
          <div>
            <label htmlFor="quality-rule" className="block text-sm font-medium">
              {t('quality.filterLabel')}
            </label>
            <select
              id="quality-rule"
              value={rule}
              onChange={(e) => setRule(e.target.value as CheckRule | '')}
              className="mt-1 block min-h-control w-full rounded-lg border border-slate-500 bg-white px-3 text-base sm:w-auto dark:border-slate-500 dark:bg-slate-900"
            >
              <option value="">{t('quality.filterAll')}</option>
              {rules.map((r) => (
                <option key={r} value={r}>
                  {t(`quality.ruleName.${r}`)} ({findings.filter((f) => f.rule === r).length})
                </option>
              ))}
            </select>
          </div>
        )}
        {checks.data && shown.length > 0 && <FindingList report={{ ...checks.data, findings: shown }} />}
      </section>

      <section aria-labelledby={datesId} className="space-y-3">
        <h2 id={datesId} className="text-xl font-semibold">
          {t('quality.dates')}
        </h2>
        <DateNormalizer />
      </section>
    </div>
  )
}
