import { ErrorState, Loading, PageHeader } from '../../../shared/components'
import { usePolicySet } from '../api'
import { Workspace } from '../components/Workspace'

export function PoliciesPage() {
  const policySet = usePolicySet()
  return (
    <>
      <PageHeader title="Policies" subtitle="Exceptions to the privacy mode of your applications. Each policy says what to do when a request matches, and for which applications" />
      {policySet.isPending ? (
        <Loading />
      ) : !policySet.data ? (
        <div className="rounded-xl border border-line bg-surface">
          <ErrorState error={policySet.error} onRetry={() => void policySet.refetch()} />
        </div>
      ) : (
        // Mounted once, so that a refetch after saving does not replace the text being edited.
        <Workspace set={policySet.data} />
      )}
    </>
  )
}
