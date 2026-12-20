import { useState } from 'react'
import { Button, EmptyState, ErrorState, Loading, PageHeader, Select, StatTile } from '../../../shared/components'
import { useApplicationOptions, useUsage, type UsageRange } from '../api'
import { KeyDetail } from '../components/KeyDetail'
import { KeysTable } from '../components/KeysTable'
import { compact, costText, count, keysToCsv } from '../format'

const ranges = [
  { value: '30d', label: 'Last 30 days' },
  { value: '7d', label: 'Last 7 days' },
  { value: '24h', label: 'Last 24 hours' },
]

function download(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/csv' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  URL.revokeObjectURL(url)
}

export function UsagePage() {
  const [range, setRange] = useState<UsageRange>('30d')
  const [applicationId, setApplicationId] = useState('')
  const [chosenKey, setChosenKey] = useState<string>()
  const applications = useApplicationOptions()
  const usage = useUsage({ range, applicationId: applicationId || undefined })
  const data = usage.data
  const selected = data?.keys.find((key) => key.api_key_id === chosenKey) ?? data?.keys[0]

  return (
    <>
      <PageHeader
        title="Usage"
        subtitle="Requests, tokens and cost for every API key"
        actions={
          <>
            <Select
              placeholder="All applications"
              label="Application"
              className="min-w-[170px]"
              value={applicationId}
              onValueChange={(value) => setApplicationId(value)}
              options={[
                { value: '', label: 'All applications' },
                ...(applications.data ?? []).map((app) => ({ value: app.id, label: app.name })),
              ]}
            />
            <Select
              placeholder="Select a range"
              label="Range"
              className="min-w-[140px]"
              value={range}
              onValueChange={(value) => setRange(value as UsageRange)}
              options={ranges}
            />
            <Button
              className="self-end"
              disabled={!data || data.keys.length === 0}
              onClick={() => data && download('weir-usage.csv', keysToCsv(data.keys))}
            >
              Export CSV
            </Button>
          </>
        }
      />

      {usage.isPending ? (
        <Loading />
      ) : !data ? (
        <ErrorState error={usage.error} onRetry={() => void usage.refetch()} />
      ) : data.keys.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No usage yet" description="Requests show up here once an app sends traffic through Weir." />
        </div>
      ) : (
        <>
          <section aria-label="Totals" className="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-4">
            <StatTile
              label="Requests"
              value={compact(data.totals.requests)}
              hint={`Across ${count(data.keys.length)} ${data.keys.length === 1 ? 'key' : 'keys'}`}
            />
            <StatTile label="Input tokens" value={compact(data.totals.tokens_in)} hint="After masking" />
            <StatTile label="Output tokens" value={compact(data.totals.tokens_out)} hint="Including local models" />
            <StatTile
              label="Estimated cost"
              value={costText(data.totals.cost_usd)}
              tone={data.totals.cost_usd === null ? 'empty' : 'ink'}
              hint="Local models count as $0"
            />
          </section>
          <KeysTable keys={data.keys} selectedId={selected?.api_key_id} onSelect={setChosenKey} />
          {selected && <KeyDetail key={selected.api_key_id} keyUsage={selected} range={range} />}
        </>
      )}
    </>
  )
}
