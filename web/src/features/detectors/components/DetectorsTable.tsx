import { useState } from 'react'
import { errorMessage } from '../../../shared/api'
import { Button, Card, EmptyState, Field, Table, Toggle } from '../../../shared/components'
import { useDeleteCustomDetector, useUpdateDetector, type Detector } from '../api'

const packNames: Record<Detector['pack'], string> = {
  global: 'Global',
  indonesia: 'Indonesia',
  secrets: 'Secrets',
  ner: 'Names and addresses',
  custom: 'Custom',
}

const classOptions: { value: Detector['data_class']; label: string }[] = [
  { value: 'public', label: 'Public' },
  { value: 'internal', label: 'Internal' },
  { value: 'confidential', label: 'Confidential' },
  { value: 'restricted', label: 'Restricted' },
]

const hits = new Intl.NumberFormat('en-US')

export function DetectorsTable({ detectors }: { detectors: Detector[] }) {
  const [search, setSearch] = useState('')
  const update = useUpdateDetector()
  const remove = useDeleteCustomDetector()
  const term = search.trim().toLowerCase()
  const shown = term ? detectors.filter((item) => item.name.toLowerCase().includes(term)) : detectors
  const pendingId = update.isPending ? update.variables.id : undefined

  return (
    <Card title="All detectors" className="flex-[3_1_560px]" padding="md">
      <Field
        label="Search"
        type="search"
        placeholder="Detector name"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        className="max-w-[260px]"
      />
      {(update.isError || remove.isError) && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {errorMessage(update.error ?? remove.error)}
        </p>
      )}
      {shown.length === 0 ? (
        <EmptyState
          title={detectors.length === 0 ? 'No detectors yet' : 'No detectors match'}
          description={detectors.length === 0 ? 'Detectors appear here once the server has loaded its packs.' : 'Try another name.'}
        />
      ) : (
        <Table label="Detectors" minWidth={760} bordered>
          <thead>
            <tr>
              <th scope="col" className="w-[22%]">Detector</th>
              <th scope="col" className="w-[12%]">Pack</th>
              <th scope="col" className="w-[18%]">How it checks</th>
              <th scope="col" className="w-[16%]">Data class</th>
              <th scope="col" className="w-[12%]">Enabled</th>
              <th scope="col" className="w-[10%]">Hits (24h)</th>
              <th scope="col" className="w-[10%]">
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.map((item) => {
              const locked = item.pack === 'secrets'
              const busy = pendingId === item.detector_id
              return (
                <tr key={item.detector_id}>
                  <th scope="row">{item.name}</th>
                  <td>{item.pack === 'custom' ? <span className="text-local">Custom</span> : packNames[item.pack]}</td>
                  <td>{item.method}</td>
                  <td>
                    <select
                      aria-label={`Data class of ${item.name}`}
                      value={item.data_class}
                      disabled={busy}
                      onChange={(event) =>
                        update.mutate({
                          id: item.detector_id,
                          patch: { data_class: event.target.value as Detector['data_class'] },
                        })
                      }
                      className="h-9 rounded-lg border border-input bg-surface px-2 text-[13px] text-ink"
                    >
                      {classOptions.map((option) => (
                        <option key={option.value} value={option.value}>
                          {option.label}
                        </option>
                      ))}
                    </select>
                  </td>
                  <td>
                    {locked ? (
                      <span className="text-xs text-muted">Always on</span>
                    ) : (
                      <Toggle
                        label={`Enable ${item.name}`}
                        checked={item.enabled}
                        disabled={busy}
                        onChange={(enabled) => update.mutate({ id: item.detector_id, patch: { enabled } })}
                      />
                    )}
                  </td>
                  <td className="font-mono">{hits.format(item.hits_24h)}</td>
                  <td>
                    {item.custom_id && (
                      <Button
                        size="sm"
                        aria-label={`Remove ${item.name}`}
                        disabled={remove.isPending}
                        onClick={() => remove.mutate(item.custom_id as string)}
                      >
                        Remove
                      </Button>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </Table>
      )}
      {detectors.some((item) => item.pack === 'secrets') && (
        <p className="m-0 text-xs text-muted">Secret detection is always on.</p>
      )}
    </Card>
  )
}
