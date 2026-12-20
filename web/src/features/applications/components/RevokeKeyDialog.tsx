import { useState, type FormEvent } from 'react'
import { Dialog, FieldShell, Input } from '../../../shared/components'
import { useRevokeKey, type ApiKey, type Application } from '../api'
import { formErrors, maskedKey, requestCount } from '../format'
import { FormFooter } from './FormParts'

interface RevokeKeyDialogProps {
  application: Application
  apiKey: ApiKey
  /** Requests of this key in the last 24 hours, when known. */
  requests: number | undefined
  onClose: () => void
}

export function RevokeKeyDialog({ application, apiKey, requests, onClose }: RevokeKeyDialogProps) {
  const revoke = useRevokeKey(application.id)
  const [typed, setTyped] = useState('')
  const confirmed = typed.trim() === apiKey.name

  function submit(event: FormEvent) {
    event.preventDefault()
    if (confirmed) revoke.mutate(apiKey.id, { onSuccess: onClose })
  }

  return (
    <Dialog
      title="Revoke this key?"
      subtitle={`${apiKey.name} · ${maskedKey(apiKey)} · ${application.name}`}
      onClose={onClose}
    >
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div role="alert" className="flex flex-col gap-2 rounded-[10px] bg-danger-soft px-4 py-3.5 text-[13px] leading-[1.55] text-[#7a1d14]">
          <strong className="font-semibold">This cannot be undone.</strong>
          <span>
            Every request using this key will be refused right away.
            {requests !== undefined &&
              ` ${application.name} made ${requestCount(requests)} with it in the last 24 hours.`}
          </span>
        </div>
        <div className="flex flex-col gap-1.5 text-[13px] leading-[1.55] text-secondary">
          <span>Usage history and audit events for this key are kept.</span>
          <span>If the key was leaked, create a new one first so the app keeps working.</span>
        </div>
        <FieldShell
          label={
            <>
              Type <code className="font-mono text-danger">{apiKey.name}</code> to confirm
            </>
          }
        >
          {(control) => (
            <Input
              type="text"
              {...control}
              autoComplete="off"
              placeholder={apiKey.name}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
            />
          )}
        </FieldShell>
        <FormFooter
          submitLabel="Revoke key"
          variant="danger"
          disabled={!confirmed}
          pending={revoke.isPending}
          onCancel={onClose}
          message={formErrors(revoke.error).message}
        />
      </form>
    </Dialog>
  )
}
