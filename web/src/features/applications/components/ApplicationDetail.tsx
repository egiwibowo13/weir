import { useState } from 'react'
import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { cn } from '../../../shared/cn'
import { Button, ErrorState, Loading, SegmentedControl, type PrivacyMode } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useKeys, useUpdateApplication, type ApiKey, type Application } from '../api'
import { date, formErrors, keyStatus, maskedKey } from '../format'
import { CreateKeyDialog } from './CreateKeyDialog'
import { EditApplicationDialog } from './EditApplicationDialog'
import { FormError, modeOptions } from './FormParts'
import { RevokeKeyDialog } from './RevokeKeyDialog'

const modeHelp: Record<PrivacyMode, string> = {
  monitor: 'Detects and logs sensitive data but never changes a request. Use it to try policies on real traffic.',
  balanced:
    'Masks confidential data before it reaches cloud models and keeps restricted data on local models. If detection fails, the request continues and an alert is sent.',
  strict:
    'Confidential data only goes to providers with zero retention. Responses are fully scanned. If detection fails, the request is blocked.',
}

interface ApplicationDetailProps {
  application: Application
  usage: Schemas['Usage'] | undefined
  onDeleted: () => void
}

export function ApplicationDetail({ application, usage, onDeleted }: ApplicationDetailProps) {
  const update = useUpdateApplication(application.id)
  const [editing, setEditing] = useState(false)
  // The choice shows at once, while it is saved.
  const mode = update.isPending ? (update.variables.mode ?? application.mode) : application.mode
  const modeError = formErrors(update.error)

  return (
    <section aria-labelledby="application-detail" className="flex flex-col gap-6 rounded-xl border border-line bg-surface p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="application-detail" className="m-0 text-lg font-semibold">
            {application.name}
          </h2>
          <span className="text-[13px] text-muted">Created {date(application.created_at)}</span>
        </div>
        <Button className="!text-[13px]" onClick={() => setEditing(true)}>
          Edit settings
        </Button>
      </div>

      <div className="flex flex-wrap gap-6">
        <div className="flex min-w-0 flex-[1_1_340px] flex-col gap-3">
          <h3 className="m-0 text-sm font-semibold">Privacy mode</h3>
          <SegmentedControl
            label="Privacy mode"
            options={modeOptions}
            value={mode}
            onChange={(next) => {
              if (next !== mode && !update.isPending) update.mutate({ mode: next })
            }}
          />
          <p className="m-0 max-w-[460px] text-[13px] leading-[1.55] text-secondary">{modeHelp[mode]}</p>
          {update.isError && <FormError message={modeError.message ?? modeError.fields.mode ?? 'Privacy mode was not saved'} />}
        </div>
        <Keys application={application} usage={usage} />
      </div>

      {editing && (
        <EditApplicationDialog
          application={application}
          onClose={() => setEditing(false)}
          onDeleted={() => {
            setEditing(false)
            onDeleted()
          }}
        />
      )}
    </section>
  )
}

function Keys({ application, usage }: { application: Application; usage: Schemas['Usage'] | undefined }) {
  const keys = useKeys(application.id)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiKey>()
  const active = keys.data?.filter((key) => !key.revoked_at)
  // A key without traffic is not in the usage answer.
  const requestsOf = (key: ApiKey) => usage && (usage.keys.find((row) => row.api_key_id === key.id)?.requests ?? 0)

  return (
    <div className="flex min-w-0 flex-[1_1_340px] flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="m-0 text-sm font-semibold">API keys</h3>
        <Button size="sm" onClick={() => setCreating(true)}>
          Create key
        </Button>
      </div>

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
    </div>
  )
}
