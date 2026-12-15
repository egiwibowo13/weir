import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Button, Dialog, Field, FieldShell, Select, type PrivacyMode } from '../../../shared/components'
import { useDeleteApplication, useUpdateApplication, type Application, type ApplicationPatch } from '../api'
import { count, formatTags, formErrors, limitError, parseLimit, parseTags } from '../format'
import { FormError, FormFooter, modeOptions, RouteSelect } from './FormParts'

interface EditApplicationDialogProps {
  application: Application
  onClose: () => void
  onDeleted: () => void
}

const limitText = (limit: number | null) => (limit === null ? '' : count(limit))

export function EditApplicationDialog({ application, onClose, onDeleted }: EditApplicationDialogProps) {
  const update = useUpdateApplication(application.id)
  // What the form started with. Only fields that differ from it are sent.
  const [initial] = useState(() => ({
    name: application.name,
    mode: application.mode,
    route: application.default_route_id ?? '',
    rpm: limitText(application.rpm_limit),
    tpm: limitText(application.tpm_limit),
    tags: formatTags(application.tags),
  }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const set = (change: Partial<typeof initial>) => setForm((current) => ({ ...current, ...change }))

  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }

  function submit(event: FormEvent) {
    event.preventDefault()
    const rpm = parseLimit(form.rpm)
    const tpm = parseLimit(form.tpm)
    const tags = parseTags(form.tags)
    const invalid: Record<string, string> = {}
    if (!form.name.trim()) invalid.name = 'Enter a name'
    if (rpm === undefined) invalid.rpm_limit = limitError
    if (tpm === undefined) invalid.tpm_limit = limitError
    if (tags === undefined) invalid.tags = 'Write each tag as name: value, separated by commas'
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return

    const patch: ApplicationPatch = {}
    if (form.name !== initial.name) patch.name = form.name.trim()
    if (form.mode !== initial.mode) patch.mode = form.mode
    if (form.route !== initial.route) patch.default_route_id = form.route || null
    if (form.rpm !== initial.rpm) patch.rpm_limit = rpm
    if (form.tpm !== initial.tpm) patch.tpm_limit = tpm
    if (form.tags !== initial.tags) patch.tags = tags
    if (Object.keys(patch).length === 0) onClose()
    else update.mutate(patch, { onSuccess: onClose })
  }

  return (
    <Dialog title={`Edit ${application.name}`} subtitle="Changes apply to new requests right away" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field label="Name" value={form.name} onChange={(e) => set({ name: e.target.value })} error={errors.name} />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            label="Privacy mode"
            value={form.mode}
            onChange={(e) => set({ mode: e.target.value as PrivacyMode })}
            options={modeOptions}
            error={errors.mode}
          />
          <RouteSelect value={form.route} onChange={(route) => set({ route })} error={errors.default_route_id} />
          <Field
            label="Requests per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.rpm}
            onChange={(e) => set({ rpm: e.target.value })}
            error={errors.rpm_limit}
          />
          <Field
            label="Tokens per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.tpm}
            onChange={(e) => set({ tpm: e.target.value })}
            error={errors.tpm_limit}
          />
        </div>
        <FieldShell label="Tag requests with" hint="Shown in Activity and Usage. Never sent to the model." error={errors.tags}>
          {(control) => (
            <input
              type="text"
              {...control}
              className={`${control.className} font-mono !text-[13px]`}
              value={form.tags}
              onChange={(e) => set({ tags: e.target.value })}
            />
          )}
        </FieldShell>
        <FormFooter submitLabel="Save changes" pending={update.isPending} onCancel={onClose} message={server.message} />
      </form>
      <DeleteApplication application={application} onDeleted={onDeleted} />
    </Dialog>
  )
}

function DeleteApplication({ application, onDeleted }: { application: Application; onDeleted: () => void }) {
  const remove = useDeleteApplication(application.id)
  // Undefined until the first click, so that opening the dialog keeps its focus.
  const [confirming, setConfirming] = useState<boolean>()
  const deleteButton = useRef<HTMLButtonElement>(null)
  const keepButton = useRef<HTMLButtonElement>(null)

  // The clicked button is gone. Focus moves to the safe choice, and back.
  useEffect(() => {
    if (confirming !== undefined) (confirming ? keepButton : deleteButton).current?.focus()
  }, [confirming])
  const keys = application.key_count
  const effect = keys === 1 ? 'Revokes 1 key.' : `Revokes all ${keys} keys.`
  const message = formErrors(remove.error).message

  return (
    <div className="flex flex-col gap-2 border-t border-line-soft pt-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <span className="text-[13px] font-semibold text-danger">Delete application</span>
          <span className="text-xs text-muted">
            {keys === 0 ? '' : `${effect} `}Audit history is kept.
          </span>
        </div>
        {confirming ? (
          <div className="flex flex-wrap gap-2">
            <Button ref={keepButton} size="sm" onClick={() => setConfirming(false)}>
              Keep application
            </Button>
            <Button size="sm" variant="danger" disabled={remove.isPending} onClick={() => remove.mutate(undefined, { onSuccess: onDeleted })}>
              Delete now
            </Button>
          </div>
        ) : (
          <button
            ref={deleteButton}
            type="button"
            onClick={() => setConfirming(true)}
            className="h-10 rounded-lg border border-[#f1c7c2] bg-surface px-3.5 text-[13px] text-danger"
          >
            Delete
          </button>
        )}
      </div>
      {message && <FormError message={message} />}
    </div>
  )
}
