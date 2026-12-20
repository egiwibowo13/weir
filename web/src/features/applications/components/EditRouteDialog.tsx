import { useState, type FormEvent } from 'react'
import { Button, Dialog, ErrorState, Field, Loading, Select } from '../../../shared/components'
import { useModels, useUpdateRoute, type Route, type RoutePatch } from '../api'
import { formatSeconds, formErrors, parseRetries, parseTimeout, retriesError, timeoutError } from '../format'
import { FormFooter } from './FormParts'

interface EditRouteDialogProps {
  route: Route
  sharedWith: string[]
  onClose: () => void
}

export function EditRouteDialog({ route, sharedWith, onClose }: EditRouteDialogProps) {
  const models = useModels()
  const update = useUpdateRoute(route.id)
  const readOnly = route.managed_by_file
  const [initial] = useState(() => ({
    primary: route.primary_model_id,
    fallback: route.fallback_model_id ?? '',
    timeout: formatSeconds(route.timeout_ms),
    retries: String(route.max_retries),
  }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const set = (change: Partial<typeof initial>) => setForm((current) => ({ ...current, ...change }))
  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }

  const options = (models.data ?? []).map((model) => ({ value: model.id, label: model.display_name }))
  const fallback = form.fallback === form.primary ? '' : form.fallback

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
    if (form.primary !== initial.primary) patch.primary_model_id = form.primary
    if (fallback !== initial.fallback) patch.fallback_model_id = fallback || null
    if (form.timeout !== initial.timeout) patch.timeout_ms = timeoutMs
    if (form.retries !== initial.retries) patch.max_retries = retries
    if (Object.keys(patch).length === 0) onClose()
    else update.mutate(patch, { onSuccess: onClose })
  }

  return (
    <Dialog title={`Route ${route.name}`} subtitle="Model, fallback and retries for this application" width="lg" onClose={onClose}>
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
      {models.isPending ? (
        <Loading label="Loading models…" />
      ) : !models.data ? (
        <ErrorState error={models.error} onRetry={() => void models.refetch()} />
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
          <fieldset disabled={readOnly} className="m-0 grid min-w-0 grid-cols-1 gap-4 border-0 p-0 sm:grid-cols-2">
            <Select
              label="Primary model"
              value={form.primary}
              onChange={(e) => set({ primary: e.target.value })}
              options={options}
              error={errors.primary_model_id}
            />
            <Select
              label="Fallback"
              value={fallback}
              onChange={(e) => set({ fallback: e.target.value })}
              options={[{ value: '', label: 'None' }, ...options.filter((option) => option.value !== form.primary)]}
              error={errors.fallback_model_id}
            />
            <Field label="Timeout" value={form.timeout} onChange={(e) => set({ timeout: e.target.value })} error={errors.timeout_ms} />
            <Field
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
      )}
    </Dialog>
  )
}
