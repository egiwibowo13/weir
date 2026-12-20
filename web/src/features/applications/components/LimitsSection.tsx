import { useState, type FormEvent } from 'react'
import { Button, Card, Dialog, Field } from '../../../shared/components'
import { useUpdateApplication, type Application, type ApplicationPatch } from '../api'
import { count, formErrors, limitError, parseLimit } from '../format'
import { Facts, Hint } from './Facts'
import { FormFooter } from './FormParts'

const limitText = (limit: number | null) => (limit === null ? '' : count(limit))

export function LimitsSection({ application }: { application: Application }) {
  const [editing, setEditing] = useState(false)
  return (
    <Card
      title="Limits"
      actions={
        <Button size="sm" onClick={() => setEditing(true)}>
          Edit limits
        </Button>
      }
    >
      <Facts
        items={[
          ['Requests per minute', application.rpm_limit === null ? 'No limit' : count(application.rpm_limit)],
          ['Tokens per minute', application.tpm_limit === null ? 'No limit' : count(application.tpm_limit)],
        ]}
      />
      <Hint>Requests over a limit are refused until the minute ends. Keys can have their own lower limit.</Hint>
      {editing && <LimitsDialog application={application} onClose={() => setEditing(false)} />}
    </Card>
  )
}

function LimitsDialog({ application, onClose }: { application: Application; onClose: () => void }) {
  const update = useUpdateApplication(application.id)
  const [initial] = useState(() => ({ rpm: limitText(application.rpm_limit), tpm: limitText(application.tpm_limit) }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }

  function submit(event: FormEvent) {
    event.preventDefault()
    const rpm = parseLimit(form.rpm)
    const tpm = parseLimit(form.tpm)
    const invalid: Record<string, string> = {}
    if (rpm === undefined) invalid.rpm_limit = limitError
    if (tpm === undefined) invalid.tpm_limit = limitError
    setLocal(invalid)
    if (rpm === undefined || tpm === undefined) return

    const patch: ApplicationPatch = {}
    if (form.rpm !== initial.rpm) patch.rpm_limit = rpm
    if (form.tpm !== initial.tpm) patch.tpm_limit = tpm
    if (Object.keys(patch).length === 0) onClose()
    else update.mutate(patch, { onSuccess: onClose })
  }

  return (
    <Dialog title="Edit limits" subtitle={application.name} onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label="Requests per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.rpm}
            onChange={(e) => setForm({ ...form, rpm: e.target.value })}
            error={errors.rpm_limit}
          />
          <Field
            label="Tokens per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.tpm}
            onChange={(e) => setForm({ ...form, tpm: e.target.value })}
            error={errors.tpm_limit}
          />
        </div>
        <FormFooter submitLabel="Save limits" pending={update.isPending} onCancel={onClose} message={server.message} />
      </form>
    </Dialog>
  )
}
