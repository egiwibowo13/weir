import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { Button, EmptyState, ErrorState, Loading, PageHeader } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useApplications, useUsage } from '../api'
import { ApplicationDetail } from '../components/ApplicationDetail'
import { ApplicationsTable } from '../components/ApplicationsTable'
import { NewApplicationDialog } from '../components/NewApplicationDialog'

export function ApplicationsPage() {
  const { applicationId } = useParams()
  const navigate = useNavigate()
  const applications = useApplications()
  const usage = useUsage()
  const [creating, setCreating] = useState(false)

  const list = applications.data
  const selected = applicationId ? list?.find((item) => item.id === applicationId) : list?.[0]

  return (
    <>
      <PageHeader
        title="Applications"
        subtitle="Each app gets its own keys, privacy mode and limits"
        actions={
          <Button variant="primary" onClick={() => setCreating(true)}>
            New application
          </Button>
        }
      />

      {applications.isPending ? (
        <Loading />
      ) : !list ? (
        <ErrorState error={applications.error} onRetry={() => void applications.refetch()} />
      ) : list.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No applications yet" description="Add an application to get API keys for it." />
        </div>
      ) : (
        <>
          <ApplicationsTable
            applications={list}
            selectedId={selected?.id}
            usage={usage.data}
            usagePending={usage.isPending}
          />
          {selected ? (
            <ApplicationDetail
              // Dialogs and messages of one application do not carry over to another.
              key={selected.id}
              application={selected}
              usage={usage.data}
              onDeleted={() => void navigate(paths.applications, { replace: true })}
            />
          ) : (
            // A saved application is missing until the list has been fetched again.
            !applications.isFetching && (
              <div className="rounded-xl border border-line bg-surface">
                <EmptyState title="Application not found" description="Choose an application from the list." />
              </div>
            )
          )}
        </>
      )}

      {creating && (
        <NewApplicationDialog
          onClose={() => setCreating(false)}
          onCreated={(application) => {
            setCreating(false)
            void navigate(`${paths.applications}/${application.id}`)
          }}
        />
      )}
    </>
  )
}
