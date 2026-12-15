import { StatTile } from '../../../shared/components'
import type { Overview, Range } from '../api'
import { change, count, protectedShare } from '../format'
import { ProviderHealth } from './ProviderHealth'
import { RecentDecisions } from './RecentDecisions'
import { TopDetections } from './TopDetections'
import { TrafficChart } from './TrafficChart'

export function Dashboard({ overview, range }: { overview: Overview; range: Range }) {
  const share = protectedShare(overview)
  return (
    <>
      <section aria-label="Key numbers" className="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-4">
        <StatTile label="Requests" value={count(overview.requests.value)} hint={change(overview.requests, range)} />
        <StatTile
          label="Protected"
          tone="primary"
          value={count(overview.protected.value)}
          hint={share && `${share} had sensitive data masked`}
        />
        <StatTile
          label="Kept local"
          tone="local"
          value={count(overview.kept_local.value)}
          hint="Sensitive data sent to a local model"
        />
        <StatTile
          label="Blocked"
          tone="danger"
          value={count(overview.blocked.value)}
          hint="Stopped before reaching a model"
        />
        {/* Shows once costs are recorded. */}
        {overview.estimated_cost_usd !== null && (
          <StatTile
            label="Estimated spend"
            value={Number(overview.estimated_cost_usd).toLocaleString('en-US', { style: 'currency', currency: 'USD' })}
          />
        )}
      </section>
      <div className="flex flex-wrap gap-4">
        <TrafficChart traffic={overview.traffic} />
        <TopDetections detections={overview.top_detections} />
      </div>
      <div className="flex flex-wrap gap-4">
        <RecentDecisions recent={overview.recent} />
        <ProviderHealth providers={overview.providers} overheadMs={overview.overhead_p95_ms} />
      </div>
    </>
  )
}
