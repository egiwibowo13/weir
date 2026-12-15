import { useState, type FormEvent } from 'react'
import { Dialog, Field, Select, type PrivacyMode } from '../../../shared/components'
import { useCreateApplication, type Application } from '../api'
import { formErrors, limitError, parseLimit } from '../format'
import { FormFooter, modeOptions, RouteSelect } from './FormParts'

interface NewApplicationDialogProps {
  onClose: () => void
  onCreated: (application: Application) => void
}

export function NewApplicationDialog({ onClose, onCreated }: NewApplicationDialogProps) {
  const create = useCreateApplication()
  const [name, setName] = useState('')
  const [mode, setMode] = useState<PrivacyMode>('balanced')
  const [route, setRoute] = useState('')
  const [rpm, setRpm] = useState('')
  const [tpm, setTpm] = useState('')
  const [local, setLocal] = useState<Record<string, string>>({})

  const server = formErrors(create.error)
  const errors = { ...server.fields, ...local }

  function submit(event: FormEvent) {
    event.preventDefault()
    const rpmLimit = parseLimit(rpm)
    const tpmLimit = parseLimit(tpm)
    const invalid: Record<string, string> = {}
    if (!name.trim()) invalid.name = 'Enter a name'
    if (rpmLimit === undefined) invalid.rpm_limit = limitError
    if (tpmLimit === undefined) invalid.tpm_limit = limitError
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return
    create.mutate(
      { name: name.trim(), mode, default_route_id: route || null, rpm_limit: rpmLimit, tpm_limit: tpmLimit },
      { onSuccess: onCreated },
    )
  }

  return (
    <Dialog title="New application" width="lg" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} error={errors.name} />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            label="Privacy mode"
            value={mode}
            onChange={(e) => setMode(e.target.value as PrivacyMode)}
            options={modeOptions}
            error={errors.mode}
          />
          <RouteSelect value={route} onChange={setRoute} error={errors.default_route_id} />
        </div>
        <fieldset className="m-0 flex flex-col gap-3 rounded-xl border border-line p-4">
          <legend className="px-1.5 text-[13px] font-semibold">Rate limit</legend>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              label="Requests per minute"
              inputMode="numeric"
              placeholder="No limit"
              value={rpm}
              onChange={(e) => setRpm(e.target.value)}
              error={errors.rpm_limit}
            />
            <Field
              label="Tokens per minute"
              inputMode="numeric"
              placeholder="No limit"
              value={tpm}
              onChange={(e) => setTpm(e.target.value)}
              error={errors.tpm_limit}
            />
          </div>
          <span className="text-xs text-muted">Applies to all keys of this app. Each key can set a lower limit.</span>
        </fieldset>
        <FormFooter
          submitLabel="Create application"
          pending={create.isPending}
          onCancel={onClose}
          message={server.message}
        />
      </form>
    </Dialog>
  )
}
