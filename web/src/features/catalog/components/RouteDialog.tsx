import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { Button, Dialog, Field, Select } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useCreateRoute, useDeleteRoute, useUpdateRoute, type Model, type Route } from '../api'
import { formErrors, parseRetries, parseTimeout, retriesError, timeoutError } from '../format'
import { DeleteButton, EnabledField, Footer, FormError, ManagedNote } from './FormParts'

interface RouteDialogProps {
  /** Left out to create a route. */
  route?: Route
  models: Model[]
  onClose: () => void
  onSaved?: (route: Route) => void
}

export function RouteDialog({ route, models, onClose, onSaved }: RouteDialogProps) {
  const create = useCreateRoute()
  const update = useUpdateRoute(route?.id ?? '')
  const remove = useDeleteRoute(route?.id ?? '')
  const [name, setName] = useState(route?.name ?? '')
  const [primary, setPrimary] = useState(route?.primary_model_id ?? models[0]?.id ?? '')
  const [fallback, setFallback] = useState(route?.fallback_model_id ?? '')
  const [timeout, setTimeoutText] = useState(route ? `${route.timeout_ms / 1000} s` : '30 s')
  const [retries, setRetries] = useState(String(route?.max_retries ?? 2))
  const [enabled, setEnabled] = useState(route?.enabled ?? true)
  const [local, setLocal] = useState<Record<string, string>>({})

  const readOnly = route?.managed_by_file ?? false
  const server = formErrors(create.error ?? update.error ?? remove.error)
  const errors = { ...server.fields, ...local }
  const modelOptions = models.map((model) => ({ value: model.id, label: model.display_name }))

  function submit(event: FormEvent) {
    event.preventDefault()
    if (readOnly) return
    const timeoutMs = parseTimeout(timeout)
    const maxRetries = parseRetries(retries)
    const invalid: Record<string, string> = {}
    if (timeoutMs === undefined) invalid.timeout_ms = timeoutError
    if (maxRetries === undefined) invalid.max_retries = retriesError
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return
    const values = {
      primary_model_id: primary,
      // The fallback list leaves out the primary model.
      fallback_model_id: fallback && fallback !== primary ? fallback : null,
      timeout_ms: timeoutMs,
      max_retries: maxRetries,
    }
    const done = (saved: Route) => {
      onSaved?.(saved)
      onClose()
    }
    if (route) {
      remove.reset()
      update.mutate({ ...values, enabled }, { onSuccess: done })
    } else {
      create.mutate({ ...values, name: name.trim() }, { onSuccess: done })
    }
  }

  return (
    <Dialog title={route ? `Edit ${route.name}` : 'New route'} width="lg" onClose={onClose}>
      {readOnly && <ManagedNote />}
      {models.length === 0 && (
        <p className="m-0 text-sm text-muted">
          A route needs a model. <Link to={paths.providers}>Add one first</Link>.
        </p>
      )}
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-[18px] border-0 p-0">
          {!route && (
            <Field
              placeholder="For example, chat default"
              label="Route name"
              className="font-mono"
              hint="Apps send this as the model name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              error={errors.name}
            />
          )}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Select
              placeholder="Select a model"
              label="Primary model"
              value={primary}
              onValueChange={(value) => setPrimary(value)}
              options={modelOptions}
              error={errors.primary_model_id}
            />
            <Select
              placeholder="Select a fallback"
              label="Fallback"
              value={fallback === primary ? '' : fallback}
              onValueChange={(value) => setFallback(value)}
              options={[{ value: '', label: 'None' }, ...modelOptions.filter((option) => option.value !== primary)]}
              error={errors.fallback_model_id}
            />
            <Field
              placeholder="30 s"
              label="Timeout"
              value={timeout}
              onChange={(e) => setTimeoutText(e.target.value)}
              error={errors.timeout_ms}
            />
            <Field
              placeholder="2"
              label="Retries"
              inputMode="numeric"
              value={retries}
              onChange={(e) => setRetries(e.target.value)}
              error={errors.max_retries}
            />
          </div>
          {route && <EnabledField checked={enabled} onChange={setEnabled} />}
        </fieldset>
        {server.message && <FormError message={server.message} />}
        <Footer>
          {route && !readOnly && (
            <DeleteButton
              noun="route"
              consequence="Requests that use this route stop working until you add another."
              error={remove.isError ? server.message : undefined}
              pending={remove.isPending}
              onDelete={() => {
                update.reset()
                remove.mutate(undefined, { onSuccess: onClose })
              }}
            />
          )}
          {readOnly ? (
            <Button onClick={onClose}>Close window</Button>
          ) : (
            <>
              <Button onClick={onClose}>Cancel</Button>
              <Button
                type="submit"
                variant="primary"
                disabled={create.isPending || update.isPending || models.length === 0}
              >
                {route ? 'Save changes' : 'Create route'}
              </Button>
            </>
          )}
        </Footer>
      </form>
    </Dialog>
  )
}
