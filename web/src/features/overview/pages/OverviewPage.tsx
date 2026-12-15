import { useId, useState } from 'react'
import { ErrorState, Loading, PageHeader } from '../../../shared/components'
import { useOverview, type Range } from '../api'
import { Dashboard } from '../components/Dashboard'
import { GetStarted } from '../components/GetStarted'
import { ranges } from '../format'

export function OverviewPage() {
  const [range, setRange] = useState<Range>('24h')
  const overview = useOverview(range)
  const rangeId = useId()
  const data = overview.data

  if (data && !data.has_requests) return <GetStarted providers={data.providers} />

  return (
    <>
      <PageHeader
        title="Overview"
        subtitle={`How your AI traffic was governed in ${ranges[range].period}`}
        actions={
          <>
            <label htmlFor={rangeId} className="text-[13px] text-muted">
              Range
            </label>
            <select
              id={rangeId}
              value={range}
              onChange={(event) => setRange(event.target.value as Range)}
              className="h-10 rounded-lg border border-input bg-surface px-3 text-[13px] text-ink"
            >
              {Object.entries(ranges).map(([value, { option }]) => (
                <option key={value} value={value}>
                  {option}
                </option>
              ))}
            </select>
          </>
        }
      />
      {data ? (
        <div className="flex flex-col gap-6" aria-busy={overview.isPlaceholderData}>
          <Dashboard overview={data} range={range} />
        </div>
      ) : overview.isError ? (
        <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
      ) : (
        <Loading />
      )}
    </>
  )
}
