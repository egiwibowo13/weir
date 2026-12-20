import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { Button, EmptyState, ErrorState, Loading, PageHeader } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useApplications, useUsage } from '../api'
import { ApplicationsTable } from '../components/ApplicationsTable'
import { NewApplicationDialog } from '../components/NewApplicationDialog'
import { ApplicationPage } from './ApplicationPage'

export function ApplicationsPage() {
  const { applicationId } = useParams()
  const navigate = useNavigate()
  const applications = useApplications()
  const usage = useUsage()
  const [creating, setCreating] = useState(false)

  const list = applications.data

  return (
    <>
      {applicationId ? (
        <ApplicationPage applicationId={applicationId} />
      ) : (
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
            <ApplicationsTable
              applications={list}
              selectedId={undefined}
              usage={usage.data}
              usagePending={usage.isPending}
            />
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
