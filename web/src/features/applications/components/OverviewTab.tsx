import type { ReactNode } from 'react'
import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { buttonClass } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { ApplicationSetup } from '../api'
import { count, usageOfApp } from '../format'
import { KeysPanel } from './KeysPanel'
import { budgetOf, LimitsPanel } from './LimitsPanel'
import { modelLabel } from './modelParts'
import { Facts, panelAction } from './Facts'
import { Panel } from '../../../shared/components'
import { PostureChips, healthTone } from './providerParts'
import { PrivacyPanel } from './PrivacyPanel'
import { QuickStartPanel } from './QuickStartPanel'
import { kindLabels } from '../format'

const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 2 })

function Stat({ label, value, note, tone, last }: { label: string; value: ReactNode; note?: ReactNode; tone?: string; last?: boolean }) {
  return (
    <div className={`flex flex-col gap-1.5 px-5 py-4 ${last ? '' : 'border-r border-line-soft'}`}>
      <span className="text-xs text-muted">{label}</span>
      <span className={`text-2xl font-semibold ${tone ?? ''}`}>{value}</span>
      {note && <span className="text-xs text-muted">{note}</span>}
    </div>
  )
}

function Stats({ setup, usage }: { setup: ApplicationSetup; usage: Schemas['Usage'] | undefined }) {
  const id = setup.application.id
  const rows = usage?.keys.filter((key) => key.application_id === id) ?? []
  const sum = (pick: (key: Schemas['KeyUsage']) => number) => rows.reduce((total, key) => total + pick(key), 0)
  const summary = usage ? usageOfApp(usage, id) : undefined
  const budget = budgetOf(usage, id)
  const unknown = '…'
  return (
    <section aria-label="Last 24 hours" className="grid grid-cols-[repeat(auto-fit,minmax(170px,1fr))] overflow-hidden rounded-xl border border-line bg-surface">
      <Stat label="Requests, 24h" value={summary ? count(summary.requests) : unknown} />
      <Stat
        label="Protected"
        value={summary ? (summary.protected === null ? 'No data' : `${summary.protected}%`) : unknown}
        tone="text-primary"
        note={usage ? `${count(sum((key) => key.masked))} requests masked` : undefined}
      />
      <Stat label="Kept local" value={usage ? count(sum((key) => key.kept_local)) : unknown} tone="text-local" note="Restricted data" />
      <Stat label="Blocked" value={usage ? count(sum((key) => key.blocked)) : unknown} tone="text-danger" note="Stopped by policy" />
      <Stat
        label={budget ? 'Spend this month' : 'Cost, 24h'}
        value={
          budget
            ? usd.format(budget.spent)
            : usage
              ? usd.format(rows.reduce((total, key) => total + Number(key.cost_usd ?? 0), 0))
              : unknown
        }
        note={budget ? `of ${usd.format(budget.limit)}` : undefined}
        last
      />
    </section>
  )
}

function ModelProviderPanel({ setup, onManage }: { setup: ApplicationSetup; onManage: () => void }) {
  const { provider, primary_model: primary, fallback_model: fallback } = setup
  const health = provider ? healthTone[provider.health] : undefined
  return (
    <Panel
      title="Model and provider"
      action={
        <button type="button" onClick={onManage} className={panelAction}>
          Manage
        </button>
      }
    >
      <Facts
        items={[
          ['Primary model', primary ? modelLabel(primary) : 'None'],
          ['Fallback', fallback ? modelLabel(fallback) : <span className="text-warning">None set</span>],
          ['Provider', provider ? kindLabels[provider.kind] : 'None'],
          [
            'Health',
            health && provider ? (
              <span className="inline-flex items-center gap-1.5">
                <span aria-hidden="true" className={`size-2 rounded-full ${health[2]}`} />
                {health[0]}
                {provider.health_latency_ms !== null && ` · ${provider.health_latency_ms} ms`}
              </span>
            ) : (
              'Not available'
            ),
          ],
          ...(provider?.base_url
            ? ([['Address', <span key="a" className="font-mono text-[13px]">{provider.base_url}</span>, true]] as [string, ReactNode, boolean][])
            : []),
          ...(provider ? ([['Data posture', <PostureChips key="p" provider={provider} />, true]] as [string, ReactNode, boolean][]) : []),
        ]}
      />
    </Panel>
  )
}

interface OverviewTabProps {
  setup: ApplicationSetup
  usage: Schemas['Usage'] | undefined
  go: (tab: 'keys' | 'privacy' | 'model' | 'limits') => void
}

export function OverviewTab({ setup, usage, go }: OverviewTabProps) {
  const { application, provider } = setup
  const needsRetention =
    application.mode === 'strict' &&
    provider !== null &&
    provider.posture.zero_retention !== 'enabled' &&
    provider.posture.zero_retention !== 'local_only'

  return (
    <div className="flex flex-col gap-5">
      {needsRetention && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3.5 rounded-xl border border-[#f3d5a8] bg-[#fff8ee] px-4 py-3.5 text-[#6e3600]"
        >
          <div className="flex min-w-0 flex-[1_1_420px] flex-col gap-0.5">
            <span className="text-sm font-semibold">Strict mode needs a provider with zero retention</span>
            <span className="text-[13px] leading-normal">
              This provider has no retention setting yet, so confidential data will be kept local or blocked.
            </span>
          </div>
          <div className="flex gap-2">
            <Link to={paths.providers} className={`${buttonClass('secondary', 'sm')} border-[#e5b877] text-[#6e3600] hover:text-[#6e3600]`}>
              Set data posture
            </Link>
            <button type="button" onClick={() => go('privacy')} className="h-9 border-0 bg-transparent px-3 text-[13px] font-medium text-[#6e3600] underline">
              Change mode
            </button>
          </div>
        </div>
      )}
      <Stats setup={setup} usage={usage} />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(380px,1fr))] items-start gap-5">
        <div className="flex min-w-0 flex-col gap-5">
          <PrivacyPanel application={application} onChange={() => go('privacy')} />
          <ModelProviderPanel setup={setup} onManage={() => go('model')} />
        </div>
        <div className="flex min-w-0 flex-col gap-5">
          <QuickStartPanel setup={setup} />
          <KeysPanel application={application} usage={usage} onViewAll={() => go('keys')} />
          <LimitsPanel application={application} usage={usage} onEdit={() => go('limits')} />
        </div>
      </div>
    </div>
  )
}
