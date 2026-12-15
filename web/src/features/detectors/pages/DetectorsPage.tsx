import { useRef } from 'react'
import { Button, EmptyState, ErrorState, Loading, PageHeader } from '../../../shared/components'
import { useDetectors } from '../api'
import { AddCustomPattern } from '../components/AddCustomPattern'
import { DataClassesPanel } from '../components/DataClassesPanel'
import { DetectorsTable } from '../components/DetectorsTable'
import { PackCards } from '../components/PackCards'

export function DetectorsPage() {
  const detectors = useDetectors()
  const list = detectors.data
  const nameInput = useRef<HTMLInputElement>(null)

  return (
    <>
      <PageHeader title="Detectors" 
        subtitle="What Weir looks for, and how sensitive each finding is"
        actions={
          <Button
            variant="primary"
            onClick={() => {
              nameInput.current?.scrollIntoView?.({ block: 'center' })
              nameInput.current?.focus()
            }}
          >
            Add custom pattern
          </Button>
        }
      />
      {detectors.isPending ? (
        <Loading />
      ) : !list ? (
        <ErrorState error={detectors.error} onRetry={() => void detectors.refetch()} />
      ) : list.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No detectors yet" description="Detectors appear here once the server has loaded its packs." />
        </div>
      ) : (
        <>
          <PackCards detectors={list} />
          <div className="flex flex-wrap items-start gap-4">
            <DetectorsTable detectors={list} />
            <DataClassesPanel />
          </div>
          <AddCustomPattern nameRef={nameInput} />
        </>
      )}
    </>
  )
}
