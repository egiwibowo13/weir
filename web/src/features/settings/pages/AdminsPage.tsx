import { EmptyState, ErrorState, Loading } from '../../../shared/components'
import { useAdmins } from '../api'
import { AdminsTable } from '../components/AdminsTable'
import { InviteForm } from '../components/InviteForm'
import { SettingsHeader } from '../components/SettingsHeader'

export function AdminsPage() {
  const admins = useAdmins()
  return (
    <div className="flex flex-col gap-6">
      <SettingsHeader />
      <InviteForm />
      {admins.isPending ? (
        <Loading />
      ) : !admins.data ? (
        <ErrorState error={admins.error} onRetry={() => void admins.refetch()} />
      ) : admins.data.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No admins yet" description="Invite someone to share the work." />
        </div>
      ) : (
        <AdminsTable admins={admins.data} />
      )}
      <p className="m-0 text-[13px] text-muted">Admin sign ins and changes are recorded in Activity.</p>
    </div>
  )
}
