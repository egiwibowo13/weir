import { Link, useNavigate } from 'react-router'
import { ErrorState, Loading, PageHeader } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useApplicationSetup, useUsage } from '../api'
import { ApplicationDetail } from '../components/ApplicationDetail'

export function ApplicationPage({ applicationId }: { applicationId: string }) {
  const navigate = useNavigate()
  const setup = useApplicationSetup(applicationId)
  const usage = useUsage()

  return (
    <>
      <Link to={paths.applications} className="w-fit text-[13px] font-medium">
        All applications
      </Link>
      {setup.isPending ? (
        <Loading />
      ) : !setup.data ? (
        <ErrorState error={setup.error} onRetry={() => void setup.refetch()} />
      ) : (
        <>
          <PageHeader
            title={setup.data.application.name}
            subtitle="Model, provider, privacy, keys and limits for this app"
          />
          <ApplicationDetail
            // Dialogs and messages of one application do not carry over to another.
            key={applicationId}
            setup={setup.data}
            usage={usage.data}
            onDeleted={() => void navigate(paths.applications, { replace: true })}
          />
        </>
      )}
    </>
  )
}
