import { useState } from 'react'
import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { cn } from '../../../shared/cn'
import { Button, Card, ErrorState, Loading } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useKeys, type ApiKey, type Application } from '../api'
import { keyStatus, maskedKey } from '../format'
import { CreateKeyDialog } from './CreateKeyDialog'
import { RevokeKeyDialog } from './RevokeKeyDialog'

export function KeysSection({ application, usage }: { application: Application; usage: Schemas['Usage'] | undefined }) {
  const keys = useKeys(application.id)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey>()
  const active = keys.data?.filter((key) => !key.revoked_at)
  // A key without traffic is not in the usage answer.
  const requestsOf = (key: ApiKey) => usage && (usage.keys.find((row) => row.api_key_id === key.id)?.requests ?? 0)

  return (
    <Card
      title="API keys"
      actions={
        <Button size="sm" onClick={() => setCreating(true)}>
          Create key
        </Button>
      }
    >
      {keys.isPending ? (
        <Loading label="Loading keys…" />
      ) : !active ? (
        <ErrorState error={keys.error} onRetry={() => void keys.refetch()} />
      ) : active.length === 0 ? (
        <p className="m-0 rounded-[10px] border border-line px-3.5 py-6 text-center text-[13px] text-muted">
          No keys yet. Create a key to connect this application.
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col rounded-[10px] border border-line p-0">
          {active.map((key) => {
            const status = keyStatus(key, requestsOf(key))
            return (
              <li
                key={key.id}
                className="flex flex-wrap items-center justify-between gap-2 border-b border-line-soft px-3.5 py-3 last:border-b-0"
              >
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-medium">{key.name}</span>
                  <span className="font-mono text-xs text-muted">{maskedKey(key)}</span>
                </div>
                <div className="flex flex-wrap items-center gap-3">
                  <span className={cn('text-xs', status.warning ? 'text-warning' : 'text-muted')}>{status.text}</span>
                  <button
                    type="button"
                    aria-label={`Revoke ${key.name}`}
                    onClick={() => setRevoking(key)}
                    className="border-0 bg-transparent p-1 text-xs font-medium text-danger"
                  >
                    Revoke
                  </button>
                </div>
              </li>
            )
          })}
        </ul>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="m-0 text-xs text-muted">Keys are shown once when created. Weir stores only a hash.</p>
        <Link to={paths.usage} className="text-[13px] font-medium">
          View key usage
        </Link>
      </div>

      {creating && <CreateKeyDialog application={application} onClose={() => setCreating(false)} />}
      {revoking && (
        <RevokeKeyDialog
          application={application}
          apiKey={revoking}
          requests={requestsOf(revoking)}
          onClose={() => setRevoking(undefined)}
        />
      )}
    </Card>
  )
}
