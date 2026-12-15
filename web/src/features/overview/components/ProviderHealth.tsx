import { Link } from 'react-router'
import { cn } from '../../../shared/cn'
import { Card } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { Overview } from '../api'
import { count, providerName } from '../format'

type Provider = Overview['providers'][number]

const dots: Record<Provider['health'], string> = {
  healthy: 'bg-[#12916b]',
  slow: 'bg-[#c27803]',
  down: 'bg-danger',
  unknown: 'bg-nav-label',
}

function status({ health, latency_ms }: Provider) {
  if (health === 'down') return 'Down'
  if (health === 'unknown') return 'Not checked'
  if (health === 'slow') return latency_ms === null ? 'Slow' : `Slow, ${(latency_ms / 1000).toFixed(1)} s`
  return latency_ms === null ? 'Healthy' : `${count(latency_ms)} ms`
}

function overhead(ms: number) {
  const verdict = ms <= 20 ? 'well within' : 'above'
  return `Overhead added by Weir: ${count(ms)} ms at p95, ${verdict} the 20 ms target.`
}

export function ProviderHealth({ providers, overheadMs }: { providers: Provider[]; overheadMs: number | null }) {
  return (
    <Card
      title="Providers"
      className="flex-[1_1_280px]"
      actions={
        <Link to={paths.providers} className="text-[13px] font-medium">
          Manage
        </Link>
      }
    >
      {providers.length === 0 ? (
        <p className="m-0 text-sm text-muted">No providers connected</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {providers.map((provider) => (
            <li key={provider.id} className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-2 text-sm">
                <span aria-hidden="true" className={cn('size-2 rounded-full', dots[provider.health])} />
                {providerName(provider.slug)}
              </span>
              <span
                className={cn(
                  'font-mono text-xs',
                  provider.health === 'slow' ? 'text-warning' : provider.health === 'down' ? 'text-danger' : 'text-muted',
                )}
              >
                {status(provider)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {overheadMs !== null && <p className="m-0 text-xs leading-normal text-muted">{overhead(overheadMs)}</p>}
    </Card>
  )
}
