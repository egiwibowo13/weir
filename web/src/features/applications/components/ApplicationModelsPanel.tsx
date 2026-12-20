import { useState } from 'react'
import { Button, Chip, ConfirmDialog, ErrorState, Loading, Panel } from '../../../shared/components'
import {
  useApplicationModelIds,
  useModels,
  useProviders,
  useRemoveApplicationModel,
  useUpdateRoute,
  type ApplicationSetup,
  type Model,
} from '../api'
import { addressOf, formErrors, kindLabels } from '../format'
import { ChangeModelDialog } from './ChangeModelDialog'
import { FormError } from './FormParts'

/**
 * The models this application may use. Its default and fallback come first,
 * the rest were added. A developer picks one by its model name, or sends
 * auto for the default.
 */
export function ApplicationModelsPanel({ setup }: { setup: ApplicationSetup }) {
  const { application, route, route_shared_with: routeShared } = setup
  const ids = useApplicationModelIds(application.id)
  const models = useModels()
  const providers = useProviders()
  const remove = useRemoveApplicationModel(application.id)
  const makeDefault = useUpdateRoute(route?.id ?? '')
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<Model>()
  const fromFile = route?.managed_by_file ?? false

  const byId = new Map((models.data ?? []).map((model) => [model.id, model]))
  const defaultId = route?.primary_model_id
  const fallbackId = route?.fallback_model_id ?? undefined
  // The models of the route first, then the ones that were added.
  const order = [defaultId, fallbackId, ...(ids.data ?? [])].filter((id): id is string => Boolean(id))
  const rows = [...new Set(order)].map((id) => byId.get(id)).filter((model): model is Model => Boolean(model))
  const providerOf = (model: Model) => {
    const provider = (providers.data ?? []).find((item) => item.id === model.provider_id)
    if (!provider) return ''
    return provider.base_url ? `${kindLabels[provider.kind]} · ${addressOf(provider.base_url)}` : kindLabels[provider.kind]
  }
  const loading = ids.isPending || models.isPending
  const failed = ids.isError ? ids : models.isError ? models : undefined

  return (
    <Panel
      title="Models"
      flush
      action={
        <Button size="sm" onClick={() => setAdding(true)}>
          Add model
        </Button>
      }
    >
      <p className="m-0 px-5 py-3 text-[13px] text-muted">
        Your code can use auto, or the model name of any model here.
      </p>
      {loading ? (
        <div className="p-5">
          <Loading label="Loading models…" />
        </div>
      ) : failed ? (
        <div className="p-5">
          <ErrorState error={failed.error} onRetry={() => void failed.refetch()} />
        </div>
      ) : rows.length === 0 ? (
        <p className="m-0 border-t border-line px-5 py-8 text-center text-[13px] text-muted">
          No models yet. Add a model to use it from your code.
        </p>
      ) : (
        <ul className="m-0 flex list-none flex-col border-t border-line p-0">
          {rows.map((model) => {
            const isDefault = model.id === defaultId
            const isFallback = model.id === fallbackId
            return (
              <li
                key={model.id}
                className="flex flex-wrap items-center justify-between gap-3 border-b border-line-soft px-5 py-3 last:border-b-0"
              >
                <div className="flex min-w-0 flex-col gap-0.5">
                  <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    {model.display_name}
                    {isDefault && <Chip tone="teal">Default</Chip>}
                    {isFallback && <Chip>Fallback</Chip>}
                    {!model.enabled && <Chip tone="amber">Turned off</Chip>}
                  </span>
                  <span className="text-xs text-muted">
                    Model name <code className="font-mono text-ink">{model.provider_model}</code>
                    {providerOf(model) && ` · ${providerOf(model)}`}
                  </span>
                </div>
                <div className="flex flex-wrap gap-2">
                  {!isDefault && !fromFile && route && routeShared.length === 0 && (
                    <Button
                      size="sm"
                      disabled={makeDefault.isPending}
                      aria-label={`Make ${model.display_name} the default`}
                      onClick={() => makeDefault.mutate({ primary_model_id: model.id, ...(isFallback && { fallback_model_id: null }) })}
                    >
                      Make default
                    </Button>
                  )}
                  {!isDefault && !isFallback && (
                    <Button
                      size="sm"
                      className="text-danger"
                      aria-label={`Remove ${model.display_name}`}
                      onClick={() => setRemoving(model)}
                    >
                      Remove
                    </Button>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {makeDefault.isError && (
        <div className="px-5 pb-4">
          <FormError message={formErrors(makeDefault.error).message ?? 'The default was not changed'} />
        </div>
      )}
      {adding && (
        <ChangeModelDialog setup={setup} mode="add" taken={rows.map((model) => model.id)} onClose={() => setAdding(false)} />
      )}
      {removing && (
        <ConfirmDialog
          title={`Remove ${removing.display_name}?`}
          description="This application can no longer use the model by name. The model stays in Models and other applications keep it."
          confirmLabel="Remove model"
          pending={remove.isPending}
          error={remove.isError ? formErrors(remove.error).message : undefined}
          onConfirm={() => remove.mutate(removing.id, { onSuccess: () => setRemoving(undefined) })}
          onClose={() => {
            remove.reset()
            setRemoving(undefined)
          }}
        />
      )}
    </Panel>
  )
}
