import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { cn } from '../../../shared/cn'
import { ErrorState, Loading, Panel } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useKeys, type ApiKey, type Application } from '../api'
import { keyStatus, maskedKey } from '../format'
import { panelAction } from './Facts'

/** The active keys of one application, as a short list for the Overview tab. */
export function KeysPanel({
  application,
  usage,
  onViewAll,
}: {
  application: Application
  usage: Schemas['Usage'] | undefined
  onViewAll: () => void
}) {
  const keys = useKeys(application.id)
  const active = keys.data?.filter((key) => !key.revoked_at)
  // A key without traffic is not in the usage answer.
  const requestsOf = (key: ApiKey) => usage && (usage.keys.find((row) => row.api_key_id === key.id)?.requests ?? 0)

  return (
    <Panel
      title="API keys"
      flush
      action={
        <button type="button" onClick={onViewAll} className={panelAction}>
          View all
        </button>
      }
    >
      {keys.isPending ? (
        <div className="p-5">
          <Loading label="Loading keys…" />
        </div>
      ) : !active ? (
        <div className="p-5">
          <ErrorState error={keys.error} onRetry={() => void keys.refetch()} />
        </div>
      ) : active.length === 0 ? (
        <p className="m-0 px-5 py-6 text-center text-[13px] text-muted">
          No keys yet. Create a key to connect this application.
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {active.map((key) => {
            const status = keyStatus(key, requestsOf(key))
            return (
              <li
                key={key.id}
                className="flex flex-wrap items-center justify-between gap-2 border-b border-line-soft px-5 py-3 last:border-b-0"
              >
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-medium">{key.name}</span>
                  <span className="font-mono text-xs text-muted">{maskedKey(key)}</span>
                </div>
                <span className={cn('text-xs', status.warning ? 'text-warning' : 'text-muted')}>{status.text}</span>
              </li>
            )
          })}
        </ul>
      )}
      <p className="m-0 border-t border-line-soft px-5 py-3 text-xs text-muted">
        Keys are shown once when created. Weir stores only a hash.{' '}
        <Link to={paths.usage}>View key usage</Link>
      </p>
    </Panel>
  )
}
