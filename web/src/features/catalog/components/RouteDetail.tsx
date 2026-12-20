import { useState, type FormEvent, type ReactNode } from 'react'
import { Button, Card, Field } from '../../../shared/components'
import { cn } from '../../../shared/cn'
import { useUpdateRoute, type Model, type Route } from '../api'
import { classLabel, formatSeconds, formErrors, parseRetries, parseTimeout, retriesError, timeoutError } from '../format'
import { FormError, ManagedChip } from './FormParts'

interface RouteDetailProps {
  route: Route
  primary?: Model
  fallback?: Model
  onEdit: () => void
}

/** How a request on one route is decided, with its timeout and retries. */
export function RouteDetail({ route, primary, fallback, onEdit }: RouteDetailProps) {
  const update = useUpdateRoute(route.id)
  const [timeout, setTimeoutText] = useState(formatSeconds(route.timeout_ms))
  const [retries, setRetries] = useState(String(route.max_retries))

  const timeoutMs = parseTimeout(timeout)
  const maxRetries = parseRetries(retries)
  const changed = timeoutMs !== route.timeout_ms || maxRetries !== route.max_retries
  const server = formErrors(update.error)
  const restricted = primary?.max_class === 'restricted'

  function submit(event: FormEvent) {
    event.preventDefault()
    if (route.managed_by_file || timeoutMs === undefined || maxRetries === undefined) return
    update.mutate({ timeout_ms: timeoutMs, max_retries: maxRetries })
  }

  return (
    <Card padding="lg" aria-label={`Route ${route.name}`}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="m-0 font-mono text-lg font-semibold">{route.name}</h2>
          <span className="text-[13px] text-muted">How a request on this route is decided</span>
          {route.managed_by_file && <ManagedChip />}
        </div>
        <form noValidate onSubmit={submit} className="flex flex-wrap items-start gap-2.5">
          <Field
            placeholder="30 s"
            label="Timeout"
            className="w-28"
            disabled={route.managed_by_file}
            value={timeout}
            onChange={(e) => setTimeoutText(e.target.value)}
            error={timeoutMs === undefined ? timeoutError : server.fields.timeout_ms}
          />
          <Field
            placeholder="2"
            label="Retries"
            className="w-24"
            inputMode="numeric"
            disabled={route.managed_by_file}
            value={retries}
            onChange={(e) => setRetries(e.target.value)}
            error={maxRetries === undefined ? retriesError : server.fields.max_retries}
          />
          <div className="flex gap-2.5 self-end">
            {changed && !route.managed_by_file && (
              <Button
                type="submit"
                variant="primary"
                disabled={update.isPending || timeoutMs === undefined || maxRetries === undefined}
              >
                Save
              </Button>
            )}
            <Button onClick={onEdit}>{route.managed_by_file ? 'View route' : 'Edit route'}</Button>
          </div>
        </form>
      </div>
      {server.message && <FormError message={server.message} />}

      <div className="flex flex-wrap items-stretch gap-3">
        <Step caption="1. Request arrives" title={`App calls ${route.name}`} />
        <Step caption="2. Data is classified" title="Policies decide what happens" />
        <Step
          tone="teal"
          caption={restricted ? '3. All data classes' : `3a. ${primary ? classLabel(primary.max_class) : 'Model'}`}
          title={primary?.display_name ?? 'Unknown model'}
          note={fallback && `If it fails, ${fallback.display_name}`}
        />
        {primary && !restricted && (
          <Step tone="blue" caption="3b. Restricted" title="Not sent to this model" note="Your policies decide where it goes" />
        )}
      </div>
      <p className="m-0 text-[13px] leading-[1.55] text-secondary">
        Fallback only uses models allowed for the same data class. Restricted data never falls back to a cloud model.
      </p>
    </Card>
  )
}

const tones = {
  plain: ['border-line', 'text-muted'],
  teal: ['border-primary-line bg-primary-tint', 'text-primary'],
  blue: ['border-[#C7D5F7] bg-local-soft', 'text-local'],
} as const

function Step({ caption, title, note, tone = 'plain' }: { caption: string; title: string; note?: ReactNode; tone?: keyof typeof tones }) {
  const [box, text] = tones[tone]
  return (
    <div className={cn('flex flex-[1_1_180px] flex-col gap-1.5 rounded-[10px] border p-3.5', box)}>
      <span className={cn('text-xs', text)}>{caption}</span>
      <span className="text-sm font-medium">{title}</span>
      {note && <span className="text-xs text-muted">{note}</span>}
    </div>
  )
}
