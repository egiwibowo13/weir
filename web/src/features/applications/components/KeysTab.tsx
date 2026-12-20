import { useState } from 'react'
import type { Schemas } from '../../../shared/api'
import { Button, ErrorState, Loading, Panel, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import { useKeys, type ApiKey, type Application } from '../api'
import { count, date, maskedKey } from '../format'
import { CreateKeyDialog } from './CreateKeyDialog'
import { RevokeKeyDialog } from './RevokeKeyDialog'

const ago = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

function lastUsed(iso: string | null) {
  if (!iso) return <span className="text-muted">Never used</span>
  const minutes = Math.round((Date.parse(iso) - Date.now()) / 60_000)
  if (Math.abs(minutes) < 60) return ago.format(minutes, 'minute')
  if (Math.abs(minutes) < 24 * 60) return ago.format(Math.round(minutes / 60), 'hour')
  return ago.format(Math.round(minutes / (24 * 60)), 'day')
}

export function KeysTab({ application, usage }: { application: Application; usage: Schemas['Usage'] | undefined }) {
  const keys = useKeys(application.id)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey>()
  const active = keys.data?.filter((key) => !key.revoked_at)
  const requestsOf = (key: ApiKey) => usage && (usage.keys.find((row) => row.api_key_id === key.id)?.requests ?? 0)

  return (
    <Panel
      title="API keys"
      flush
      action={
        <Button size="sm" variant="primary" onClick={() => setCreating(true)}>
          Create key
        </Button>
      }
    >
      <p className="m-0 px-5 py-3 text-[13px] text-muted">Keys are shown once when created. Weir stores only a hash.</p>
      {keys.isPending ? (
        <div className="p-5">
          <Loading label="Loading keys…" />
        </div>
      ) : !active ? (
        <div className="p-5">
          <ErrorState error={keys.error} onRetry={() => void keys.refetch()} />
        </div>
      ) : active.length === 0 ? (
        <p className="m-0 border-t border-line px-5 py-8 text-center text-[13px] text-muted">
          No keys yet. Create a key to connect this application.
        </p>
      ) : (
        <Table label="API keys of this application" minWidth={720}>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[28%]">Key</TableHead>
              <TableHead>Created</TableHead>
              <TableHead>Expires</TableHead>
              <TableHead>Requests, 24h</TableHead>
              <TableHead>Last used</TableHead>
              <TableHead>
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {active.map((key) => {
              const requests = requestsOf(key)
              return (
                <TableRow key={key.id}>
                  <TableHead scope="row">
                    <div className="flex flex-col gap-0.5">
                      <span className="font-medium">{key.name}</span>
                      <span className="font-mono text-xs font-normal text-muted">{maskedKey(key)}</span>
                    </div>
                  </TableHead>
                  <TableCell>{date(key.created_at)}</TableCell>
                  <TableCell>{key.expires_at ? date(key.expires_at) : 'Never'}</TableCell>
                  <TableCell className="font-mono">{requests === undefined ? '…' : count(requests)}</TableCell>
                  <TableCell>{lastUsed(key.last_used_at)}</TableCell>
                  <TableCell className="text-right">
                    <Button size="sm" aria-label={`Revoke ${key.name}`} className="text-danger" onClick={() => setRevoking(key)}>
                      Revoke
                    </Button>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}
      {creating && <CreateKeyDialog application={application} onClose={() => setCreating(false)} />}
      {revoking && (
        <RevokeKeyDialog
          application={application}
          apiKey={revoking}
          requests={requestsOf(revoking)}
          onClose={() => setRevoking(undefined)}
        />
      )}
    </Panel>
  )
}
