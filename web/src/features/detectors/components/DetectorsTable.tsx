import { useState } from 'react'
import { errorMessage } from '../../../shared/api'
import { Button, Card, ConfirmDialog, EmptyState, Field, SelectControl, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, Toggle } from '../../../shared/components'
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
  const [removing, setRemoving] = useState<Detector>()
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
        <Table label="Detectors" minWidth={700} bordered>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[28%]">Detector</TableHead>
              <TableHead className="w-[18%]">How it checks</TableHead>
              <TableHead className="w-[16%]">Data class</TableHead>
              <TableHead className="w-[12%]">Enabled</TableHead>
              <TableHead className="w-[10%]">Hits (24h)</TableHead>
              <TableHead className="w-[10%]">
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {shown.map((item) => {
              const locked = item.pack === 'secrets'
              const busy = pendingId === item.detector_id
              return (
                <TableRow key={item.detector_id}>
                  <TableHead scope="row">
                    <span className="block">{item.name}</span>
                    <span className={item.pack === 'custom' ? 'block text-xs font-normal text-local' : 'block text-xs font-normal text-muted'}>
                      {packNames[item.pack]}
                    </span>
                  </TableHead>
                  <TableCell>{item.method}</TableCell>
                  <TableCell>
                    <SelectControl
                      placeholder="Select a data class"
                      aria-label={`Data class of ${item.name}`}
                      value={item.data_class}
                      disabled={busy}
                      onValueChange={(value) =>
                        update.mutate({ id: item.detector_id, patch: { data_class: value as Detector['data_class'] } })
                      }
                      options={classOptions}
                      className="h-9 w-auto min-w-[130px] text-[13px]"
                    />
                  </TableCell>
                  <TableCell>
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
                  </TableCell>
                  <TableCell className="font-mono">{hits.format(item.hits_24h)}</TableCell>
                  <TableCell>
                    {item.custom_id && (
                      <Button
                        size="sm"
                        aria-label={`Remove ${item.name}`}
                        onClick={() => setRemoving(item)}
                      >
                        Remove
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}
      {removing && (
        <ConfirmDialog
          title={`Remove ${removing.name}?`}
          description="This custom detector stops running. Policy rules that use it no longer match."
          confirmLabel="Remove detector"
          pending={remove.isPending}
          error={remove.isError ? errorMessage(remove.error) : undefined}
          onConfirm={() => remove.mutate(removing.custom_id as string, { onSuccess: () => setRemoving(undefined) })}
          onClose={() => {
            remove.reset()
            setRemoving(undefined)
          }}
        />
      )}
      {detectors.some((item) => item.pack === 'secrets') && (
        <p className="m-0 text-xs text-muted">Secret detection is always on.</p>
      )}
    </Card>
  )
}
