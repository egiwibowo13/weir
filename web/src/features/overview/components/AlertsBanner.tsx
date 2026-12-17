import { cn } from '../../../shared/cn'
import { Button } from '../../../shared/components'
import { errorMessage, useOpenAlerts, useResolveAlert } from '../../../shared/api'

const tones = {
  info: 'border-line bg-surface text-secondary',
  warning: 'border-warning bg-warning-soft text-warning',
  critical: 'border-danger bg-danger-soft text-danger',
} as const

/** Open alerts, with a way to close each one. Shows nothing when there are none. */
export function AlertsBanner() {
  const alerts = useOpenAlerts()
  const resolve = useResolveAlert()
  const items = alerts.data?.data ?? []
  if (items.length === 0) return null
  return (
    <section aria-label="Open alerts" className="flex flex-col gap-2">
      {items.map((alert) => (
        <div
          key={alert.id}
          role="alert"
          className={cn('flex items-center justify-between gap-3 rounded-xl border px-4 py-3', tones[alert.severity])}
        >
          <span className="text-sm">{alert.message}</span>
          <Button
            size="sm"
            disabled={resolve.isPending && resolve.variables === alert.id}
            onClick={() => resolve.mutate(alert.id)}
          >
            Resolve
          </Button>
        </div>
      ))}
      {resolve.isError && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {errorMessage(resolve.error)}
        </p>
      )}
    </section>
  )
}
