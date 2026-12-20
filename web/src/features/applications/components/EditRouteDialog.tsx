import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field } from '../../../shared/components'
import { useUpdateRoute, type Route, type RoutePatch } from '../api'
import { formatSeconds, formErrors, parseRetries, parseTimeout, retriesError, timeoutError } from '../format'
import { FormFooter } from './FormParts'

interface EditRouteDialogProps {
  route: Route
  sharedWith: string[]
  onClose: () => void
}

/** Timeout and retries of the route. The models are chosen in Change model. */
export function EditRouteDialog({ route, sharedWith, onClose }: EditRouteDialogProps) {
  const update = useUpdateRoute(route.id)
  const readOnly = route.managed_by_file
  const [initial] = useState(() => ({ timeout: formatSeconds(route.timeout_ms), retries: String(route.max_retries) }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const set = (change: Partial<typeof initial>) => setForm((current) => ({ ...current, ...change }))
  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (readOnly) return
    const timeoutMs = parseTimeout(form.timeout)
    const retries = parseRetries(form.retries)
    const invalid: Record<string, string> = {}
    if (timeoutMs === undefined) invalid.timeout_ms = timeoutError
    if (retries === undefined) invalid.max_retries = retriesError
    setLocal(invalid)
    if (timeoutMs === undefined || retries === undefined) return

    const patch: RoutePatch = {}
    if (form.timeout !== initial.timeout) patch.timeout_ms = timeoutMs
    if (form.retries !== initial.retries) patch.max_retries = retries
    if (Object.keys(patch).length === 0) onClose()
    else update.mutate(patch, { onSuccess: onClose })
  }

  return (
    <Dialog title="Timeout and retries" subtitle="For this application" onClose={onClose}>
      {readOnly && (
        <p role="status" className="m-0 rounded-[10px] bg-local-soft px-3.5 py-3 text-[13px] text-local">
          Set in weir.yaml. Change it in the file, not here.
        </p>
      )}
      {sharedWith.length > 0 && !readOnly && (
        <p className="m-0 text-[13px] text-warning">
          This route is shared with {sharedWith.length} {sharedWith.length === 1 ? 'app' : 'apps'}. Changes apply to all
          of them.
        </p>
      )}
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <fieldset disabled={readOnly} className="m-0 grid min-w-0 grid-cols-1 gap-4 border-0 p-0 sm:grid-cols-2">
          <Field
            placeholder="30 s"
            label="Timeout"
            value={form.timeout}
            onChange={(e) => set({ timeout: e.target.value })}
            error={errors.timeout_ms}
          />
          <Field
            placeholder="2"
            label="Retries"
            inputMode="numeric"
            value={form.retries}
            onChange={(e) => set({ retries: e.target.value })}
            error={errors.max_retries}
          />
        </fieldset>
        {readOnly ? (
          <div className="flex justify-end">
            <Button onClick={onClose}>Close window</Button>
          </div>
        ) : (
          <FormFooter submitLabel="Save changes" pending={update.isPending} onCancel={onClose} message={server.message} />
        )}
      </form>
    </Dialog>
  )
}
