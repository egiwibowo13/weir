import { useState, type FormEvent } from 'react'
import { Dialog, Field } from '../../../shared/components'
import { useModels, useRoutes, useUpdateProvider, type Application, type Provider } from '../api'
import { formErrors, others, providerName } from '../format'
import { FormFooter } from './FormParts'

interface ProviderKeyDialogProps {
  provider: Provider
  application: Application
  onClose: () => void
}

/** Names of the other applications whose routes use a model of the provider. */
function otherApps(provider: Provider, application: Application, routes: ReturnType<typeof useRoutes>['data'], models: ReturnType<typeof useModels>['data']) {
  if (!routes || !models) return undefined
  const modelIds = new Set(models.filter((model) => model.provider_id === provider.id).map((model) => model.id))
  const names = new Set<string>()
  for (const route of routes) {
    const uses = modelIds.has(route.primary_model_id) || (route.fallback_model_id && modelIds.has(route.fallback_model_id))
    if (uses) route.used_by.forEach((name) => names.add(name))
  }
  names.delete(application.name)
  return [...names].sort()
}

export function ProviderKeyDialog({ provider, application, onClose }: ProviderKeyDialogProps) {
  const routes = useRoutes()
  const models = useModels()
  const update = useUpdateProvider(provider.id)
  const [apiKey, setApiKey] = useState('')
  const [local, setLocal] = useState<string>()
  const server = formErrors(update.error)
  const names = otherApps(provider, application, routes.data, models.data)
  const failed = routes.isError || models.isError
  const checking = !names && !failed

  function submit(event: FormEvent) {
    event.preventDefault()
    if (!apiKey.trim()) {
      setLocal('Enter the new key')
      return
    }
    setLocal(undefined)
    update.mutate({ api_key: apiKey.trim() }, { onSuccess: onClose })
  }

  return (
    <Dialog title="Change API key" subtitle={providerName(provider)} onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div role="status" className="flex flex-col gap-1 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[13px] text-warning">
          {checking ? (
            <span>Checking which apps use this provider…</span>
          ) : failed ? (
            <span>Weir could not check which apps use this provider. The new key applies to all of them.</span>
          ) : names!.length === 0 ? (
            <span>No other apps use this provider.</span>
          ) : (
            <>
              <span className="font-semibold">Used by {others(names!.length)}</span>
              <span>{names!.join(', ')}</span>
            </>
          )}
          <span>This is a global change. Every app that uses this provider gets the new key.</span>
        </div>
        <Field
          label="New API key"
          type="password"
          autoComplete="off"
          hint={provider.has_credentials ? 'The stored key is replaced' : 'No key is stored yet'}
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          error={local ?? server.fields.api_key}
        />
        <FormFooter
          submitLabel="Save key"
          pending={update.isPending}
          disabled={checking}
          onCancel={onClose}
          message={server.message}
        />
      </form>
    </Dialog>
  )
}
