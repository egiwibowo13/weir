import { cn } from '../../../shared/cn'
import { Card } from '../../../shared/components'
import type { Overview } from '../api'
import { clockTime, count, shortDate } from '../format'

// From the top of a bar to its bottom, as in the design.
const series = [
  { key: 'blocked', label: 'Blocked', color: 'bg-danger' },
  { key: 'kept_local', label: 'Kept local', color: 'bg-local' },
  { key: 'masked', label: 'Masked', color: 'bg-primary' },
  { key: 'allowed', label: 'Allowed', color: 'bg-nav-text' },
] as const

type Bucket = Overview['traffic'][number]

const total = (bucket: Bucket) => series.reduce((sum, s) => sum + bucket[s.key], 0)

export function TrafficChart({ traffic }: { traffic: Bucket[] }) {
  // A day is cut into hours, longer ranges into days.
  const hourly = traffic.length === 24
  const when = (bucket: Bucket) => (hourly ? clockTime : shortDate)(new Date(bucket.start))
  const highest = Math.max(0, ...traffic.map(total))
  const busiest = traffic.find((bucket) => total(bucket) === highest)
  const quarters = new Set([0, 1, 2, 3].map((quarter) => Math.floor((quarter * traffic.length) / 4)))
  const marks = traffic.filter((_, index) => quarters.has(index))
  const summary = series
    .toReversed()
    .map((s) => `${count(traffic.reduce((sum, b) => sum + b[s.key], 0))} ${s.label.toLowerCase()}`)
    .join(', ')

  return (
    <Card title="Traffic by decision" className="flex-[2_1_520px] gap-4">
      <ul className="m-0 flex list-none flex-wrap gap-3.5 p-0 text-xs text-muted">
        {series.toReversed().map((s) => (
          <li key={s.key} className="inline-flex items-center gap-1.5">
            <span aria-hidden="true" className={cn('size-2.5 rounded-xs', s.color)} />
            {s.label}
          </li>
        ))}
      </ul>
      {!busiest || highest === 0 ? (
        <p className="m-0 flex h-[200px] items-center justify-center text-sm text-muted">No requests in this range</p>
      ) : (
        <>
          <div
            role="img"
            aria-label={`Requests per ${hourly ? 'hour' : 'day'}: ${summary}. Busiest ${hourly ? 'hour starts at' : 'day starts on'} ${when(busiest)}`}
            className="flex h-[200px] items-end gap-1.5 border-b border-line pb-1"
          >
            {traffic.map((bucket) => (
              <div
                key={bucket.start}
                title={`${when(bucket)}: ${series
                  .toReversed()
                  .map((s) => `${count(bucket[s.key])} ${s.label.toLowerCase()}`)
                  .join(', ')}`}
                className="flex h-full min-w-0 flex-1 flex-col justify-end"
              >
                {series.map((s) =>
                  bucket[s.key] > 0 ? (
                    <div
                      key={s.key}
                      className={cn('min-h-px', s.color, s.key === 'allowed' && 'rounded-t-[3px]')}
                      style={{ height: `${(bucket[s.key] / highest) * 100}%` }}
                    />
                  ) : null,
                )}
              </div>
            ))}
          </div>
          <div aria-hidden="true" className="flex justify-between font-mono text-[11px] text-muted">
            {marks.map((bucket) => (
              <span key={bucket.start}>{when(bucket)}</span>
            ))}
            <span>Now</span>
          </div>
        </>
      )}
    </Card>
  )
}
