import { useId, useState } from 'react'
import { cn } from '../../../shared/cn'
import { ErrorState, Loading, PageHeader, SelectControl } from '../../../shared/components'
import { useOverview, type Range } from '../api'
import { AlertsBanner } from '../components/AlertsBanner'
import { Dashboard } from '../components/Dashboard'
import { GetStarted } from '../components/GetStarted'
import { ranges } from '../format'

export function OverviewPage() {
  const [range, setRange] = useState<Range>('24h')
  const overview = useOverview(range)
  const rangeId = useId()
  const data = overview.data

  if (data && !data.has_requests) {
    return (
      <>
        <AlertsBanner />
        <GetStarted providers={data.providers} />
      </>
    )
  }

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
            <SelectControl
              placeholder="Select a range"
              id={rangeId}
              value={range}
              onValueChange={(value) => setRange(value as Range)}
              options={Object.entries(ranges).map(([value, { option }]) => ({ value, label: option }))}
              className="w-auto min-w-[150px]"
            />
          </>
        }
      />
      <AlertsBanner />
      {data ? (
        // Dimmed while these are still the numbers of the range chosen before.
        <div
          className={cn('flex flex-col gap-6 transition-opacity', overview.isPlaceholderData && 'opacity-50')}
          aria-busy={overview.isPlaceholderData}
        >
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
