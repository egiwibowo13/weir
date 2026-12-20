import { useState, type FormEvent } from 'react'
import { Button, ConfirmDialog, Field, FieldShell, Input, Panel } from '../../../shared/components'
import { useDeleteApplication, useUpdateApplication, type Application, type ApplicationPatch } from '../api'
import { formatTags, formErrors, parseTags } from '../format'
import { FormError } from './FormParts'

export function SettingsTab({ application, onDeleted }: { application: Application; onDeleted: () => void }) {
  return (
    <div className="flex max-w-[760px] flex-col gap-5">
      <GeneralForm application={application} />
      <DeletePanel application={application} onDeleted={onDeleted} />
    </div>
  )
}

function GeneralForm({ application }: { application: Application }) {
  const update = useUpdateApplication(application.id)
  const [initial, setInitial] = useState(() => ({ name: application.name, tags: formatTags(application.tags) }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const [saved, setSaved] = useState(false)
  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }
  const changed = form.name !== initial.name || form.tags !== initial.tags

  function submit(event: FormEvent) {
    event.preventDefault()
    const tags = parseTags(form.tags)
    const invalid: Record<string, string> = {}
    if (!form.name.trim()) invalid.name = 'Enter a name'
    if (tags === undefined) invalid.tags = 'Write each tag as name: value, separated by commas'
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return

    const patch: ApplicationPatch = {}
    if (form.name !== initial.name) patch.name = form.name.trim()
    if (form.tags !== initial.tags) patch.tags = tags
    setSaved(false)
    update.mutate(patch, {
      onSuccess: () => {
        setInitial(form)
        setSaved(true)
      },
    })
  }

  return (
    <Panel title="General">
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field
          label="Name"
          placeholder="For example, Support Copilot"
          value={form.name}
          onChange={(e) => setForm({ ...form, name: e.target.value })}
          error={errors.name}
        />
        <FieldShell label="Tag requests with" hint="Shown in Activity and Usage. Never sent to the model." error={errors.tags}>
          {(control) => (
            <Input
              type="text"
              placeholder="team: support, env: prod"
              {...control}
              className={`${control.className} font-mono text-[13px]`}
              value={form.tags}
              onChange={(e) => setForm({ ...form, tags: e.target.value })}
            />
          )}
        </FieldShell>
        {server.message && <FormError message={server.message} />}
        <div className="flex items-center justify-end gap-2.5">
          {saved && !changed && (
            <span role="status" className="mr-auto text-[13px] text-muted">
              Saved
            </span>
          )}
          <Button type="submit" variant="primary" disabled={!changed || update.isPending}>
            Save
          </Button>
        </div>
      </form>
    </Panel>
  )
}

/** Delete application. Always in view, and it asks before it deletes. */
export function DeletePanel({ application, onDeleted }: { application: Application; onDeleted: () => void }) {
  const remove = useDeleteApplication(application.id)
  const [asking, setAsking] = useState(false)
  const keys = application.key_count
  const effect = keys === 0 ? '' : keys === 1 ? 'Revokes 1 key. ' : `Revokes all ${keys} keys. `

  return (
    <section
      aria-labelledby="delete-application"
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#f1c7c2] bg-surface p-5"
    >
      <div className="flex flex-col gap-0.5">
        <h2 id="delete-application" className="m-0 text-[15px] font-semibold text-danger">
          Delete application
        </h2>
        <span className="text-[13px] text-muted">{effect}Audit history is kept.</span>
      </div>
      <Button className="border-[#f1c7c2] text-danger hover:text-danger" onClick={() => setAsking(true)}>
        Delete application
      </Button>
      {asking && (
        <ConfirmDialog
          title={`Delete ${application.name}?`}
          description={`${effect}Requests that use this application stop working. Audit history is kept. This cannot be undone.`}
          confirmLabel="Delete application"
          pending={remove.isPending}
          error={remove.isError ? formErrors(remove.error).message : undefined}
          onConfirm={() => remove.mutate(undefined, { onSuccess: onDeleted })}
          onClose={() => {
            remove.reset()
            setAsking(false)
          }}
        />
      )}
    </section>
  )
}
