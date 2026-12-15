import { ErrorState, Loading, PageHeader } from '../../../shared/components'
import { usePolicySet } from '../api'
import { Workspace } from '../components/Workspace'

export function PoliciesPage() {
  const policySet = usePolicySet()
  return (
    <>
      <PageHeader title="Policies" subtitle="Rules that decide what each request may send, and where" />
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
