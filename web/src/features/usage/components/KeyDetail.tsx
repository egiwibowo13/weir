import { useState } from 'react'
import { Link } from 'react-router'
import { cn } from '../../../shared/cn'
import { Button, Card, ErrorState, Loading, SegmentedControl } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useUsage, type KeyUsage, type UsageRange } from '../api'
import { compact, count, maskedKey, shortDay } from '../format'
import { SetBudgetDialog } from './SetBudgetDialog'

type Metric = 'requests' | 'tokens'

const metrics = [
  { value: 'requests', label: 'Requests' },
  { value: 'tokens', label: 'Tokens' },
] as const

export function KeyDetail({ keyUsage, range }: { keyUsage: KeyUsage; range: UsageRange }) {
  const [metric, setMetric] = useState<Metric>('requests')
  const [editing, setEditing] = useState(false)
  const detail = useUsage({ range, apiKeyId: keyUsage.api_key_id })
  const data = detail.data

  const values = data?.days.map((day) => (metric === 'requests' ? day.requests : day.tokens_in + day.tokens_out)) ?? []
  const highest = Math.max(0, ...values)
  const totalRequests = data?.models.reduce((sum, model) => sum + model.requests, 0) ?? 0
  const first = data?.days[0]
  const last = data?.days.at(-1)

  return (
    <Card aria-label={`Details of ${keyUsage.name}`} padding="lg" className="gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="m-0 text-lg font-semibold">
            {keyUsage.name}{' '}
            <span className="font-mono text-[13px] font-normal text-muted">{maskedKey(keyUsage)}</span>
          </h2>
          <span className="text-[13px] text-muted">{keyUsage.application}</span>
        </div>
        <Button size="sm" onClick={() => setEditing(true)}>
          {keyUsage.budget ? 'Edit budget' : 'Set budget'}
        </Button>
      </div>

      {detail.isPending ? (
        <Loading />
      ) : !data ? (
        <ErrorState error={detail.error} onRetry={() => void detail.refetch()} />
      ) : (
        <div className="flex flex-wrap gap-6">
          <div className="flex min-w-0 flex-[2_1_420px] flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="m-0 text-sm font-semibold">{metric === 'requests' ? 'Requests per day' : 'Tokens per day'}</h3>
              <SegmentedControl label="Metric" options={metrics} value={metric} onChange={setMetric} size="sm" />
            </div>
            {data.days.length === 0 || highest === 0 ? (
              <p className="m-0 flex h-40 items-center justify-center text-sm text-muted">No usage in this range</p>
            ) : (
              <>
                <div
                  role="img"
                  aria-label={`${metric === 'requests' ? 'Requests' : 'Tokens'} per day, ${data.days.length} days, highest ${compact(highest)}`}
                  className="flex h-40 items-end gap-1 border-b border-line pb-0.5"
                >
                  {data.days.map((day, index) => (
                    <div
                      key={day.day}
                      title={`${shortDay(day.day)}: ${count(values[index] ?? 0)}`}
                      className={cn('min-h-px flex-1 rounded-t-[3px]', metric === 'requests' ? 'bg-primary' : 'bg-local')}
                      style={{ height: `${((values[index] ?? 0) / highest) * 100}%` }}
                    />
                  ))}
                </div>
                <div aria-hidden="true" className="flex justify-between font-mono text-[11px] text-muted">
                  <span>{first ? shortDay(first.day) : ''}</span>
                  <span>{last ? shortDay(last.day) : ''}</span>
                </div>
              </>
            )}
          </div>

          <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-3">
            <h3 className="m-0 text-sm font-semibold">Where this key's traffic went</h3>
            {data.models.length === 0 ? (
              <p className="m-0 text-[13px] text-muted">No requests yet</p>
            ) : (
              <ul className="m-0 flex list-none flex-col gap-2.5 p-0 text-[13px]">
                {data.models.map((model) => (
                  <li key={model.model_id} className="flex justify-between gap-2">
                    <span>{model.model}</span>
                    <span className="font-mono text-muted">
                      {totalRequests > 0 ? Math.round((model.requests / totalRequests) * 100) : 0}%
                    </span>
                  </li>
                ))}
              </ul>
            )}
            <dl className="m-0 flex flex-col gap-2.5 border-t border-line-soft pt-3 text-[13px]">
              <div className="flex justify-between gap-2">
                <dt>Masked requests</dt>
                <dd className="m-0 font-mono text-primary">{count(keyUsage.masked)}</dd>
              </div>
              <div className="flex justify-between gap-2">
                <dt>Blocked requests</dt>
                <dd className="m-0 font-mono text-danger">{count(keyUsage.blocked)}</dd>
              </div>
              <div className="flex justify-between gap-2">
                <dt>Rate limited</dt>
                <dd className="m-0 font-mono text-muted">{count(keyUsage.rate_limited)}</dd>
              </div>
            </dl>
            <Link to={paths.activity} className="text-[13px] font-medium">
              See this key in Activity
            </Link>
          </div>
        </div>
      )}
      {editing && <SetBudgetDialog keyUsage={keyUsage} onClose={() => setEditing(false)} />}
    </Card>
  )
}
