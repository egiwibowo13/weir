import { useState } from 'react'
import { errorMessage, useSession } from '../../../shared/api'
import { Button, Card, Dialog, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import { useCancelInvite, useRemoveAdmin, type AdminAccount } from '../api'

const date = (iso: string | null) =>
  iso ? new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : 'Not yet'

function lastSignIn(iso: string | null) {
  if (!iso) return 'Never'
  const when = new Date(iso)
  const time = when.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  return when.toDateString() === new Date().toDateString() ? `Today, ${time}` : date(iso)
}

export function AdminsTable({ admins }: { admins: AdminAccount[] }) {
  const session = useSession()
  const cancel = useCancelInvite()
  const remove = useRemoveAdmin()
  const [removing, setRemoving] = useState<AdminAccount>()

  return (
    <Card padding="none" aria-label="Admins" className="overflow-hidden">
      <Table label="Admins" minWidth={720}>
        <TableHeader>
          <TableRow>
            <TableHead className="w-[40%]">Admin</TableHead>
            <TableHead className="w-[20%]">Admin since</TableHead>
            <TableHead className="w-[22%]">Last sign in</TableHead>
            <TableHead className="w-[18%]">Action</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {admins.map((admin) => {
            const invited = admin.status === 'invited'
            const you = !invited && admin.id !== undefined && admin.id === session.data?.id
            return (
              <TableRow key={admin.id ?? admin.invite_id ?? admin.email}>
                <TableHead scope="row">
                  <div className="flex flex-col gap-0.5">
                    <span className="font-semibold">
                      {invited ? 'Invite pending' : (admin.name ?? admin.email)}
                      {you && <span className="text-xs font-normal text-muted"> (you)</span>}
                    </span>
                    <span className="text-xs font-normal text-muted">{admin.email}</span>
                  </div>
                </TableHead>
                <TableCell>{invited ? `Sent ${date(admin.invited_at)}` : date(admin.admin_since)}</TableCell>
                <TableCell>{invited ? 'Not yet' : lastSignIn(admin.last_login_at)}</TableCell>
                <TableCell>
                  {admin.is_owner ? (
                    <span className="text-xs text-muted">Owner</span>
                  ) : invited ? (
                    <Button
                      size="sm"
                      aria-label={`Cancel invite for ${admin.email}`}
                      disabled={cancel.isPending || !admin.invite_id}
                      onClick={() => admin.invite_id && cancel.mutate(admin.invite_id)}
                    >
                      Cancel invite
                    </Button>
                  ) : you ? null : (
                    <Button
                      size="sm"
                      aria-label={`Remove ${admin.name ?? admin.email}`}
                      className="border-[#F1C7C2] text-danger hover:text-danger"
                      onClick={() => setRemoving(admin)}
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
      {cancel.isError && (
        <p role="alert" className="m-0 px-3 pb-3 text-[13px] text-danger">
          {errorMessage(cancel.error)}
        </p>
      )}

      {removing && (
        <Dialog
          title="Remove this admin?"
          subtitle={removing.email}
          onClose={() => {
            setRemoving(undefined)
            remove.reset()
          }}
        >
          <p className="m-0 text-[13px] leading-[1.55] text-secondary">
            They lose access to the dashboard right away. Their past changes stay in Activity.
          </p>
          {remove.isError && (
            <p role="alert" className="m-0 text-[13px] text-danger">
              {errorMessage(remove.error)}
            </p>
          )}
          <div className="flex justify-end gap-2.5">
            <Button
              onClick={() => {
                setRemoving(undefined)
                remove.reset()
              }}
            >
              Cancel
            </Button>
            <Button
              variant="danger"
              disabled={remove.isPending || !removing.id}
              onClick={() => removing.id && remove.mutate(removing.id, { onSuccess: () => setRemoving(undefined) })}
            >
              Remove admin
            </Button>
          </div>
        </Dialog>
      )}
    </Card>
  )
}
