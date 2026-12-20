import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field } from '../../../shared/components'
import { useDeleteProvider, useTestProvider, useUpdateProvider, type Provider } from '../api'
import { formatDate, formErrors, kindLabels, providerName } from '../format'
import { ConnectionTest } from './ConnectionTest'
import { DeleteButton, EnabledField, Footer, FormError, ManagedNote } from './FormParts'
import { postureBody, PostureFields, type PostureValues } from './PostureFields'

export function EditProviderDialog({ provider, onClose }: { provider: Provider; onClose: () => void }) {
  const update = useUpdateProvider(provider.id)
  const remove = useDeleteProvider(provider.id)
  const test = useTestProvider()
  const [address, setAddress] = useState(provider.base_url ?? '')
  const [apiKey, setApiKey] = useState('')
  const [enabled, setEnabled] = useState(provider.enabled)
  const [posture, setPosture] = useState<PostureValues>({
    location: provider.posture.location,
    zero_retention: provider.posture.zero_retention,
    training_use: provider.posture.training_use,
    source_url: provider.posture.source_url ?? '',
  })

  const readOnly = provider.managed_by_file
  const showAddress = provider.kind === 'ollama' || provider.kind === 'openai_compatible' || provider.base_url !== null
  // An Ollama server can have a stored key too, set through the API or weir.yaml.
  const showKey = !readOnly && (provider.kind !== 'ollama' || provider.has_credentials)
  const server = formErrors(update.error ?? remove.error)
  // An error of a field that is not on screen must not be lost.
  const rendered = ['location', 'zero_retention', 'training_use', 'source_url']
  if (showAddress) rendered.push('base_url')
  if (showKey) rendered.push('api_key')
  const unrendered = Object.entries(server.fields)
    .filter(([field]) => !rendered.includes(field))
    .map(([, problem]) => problem)
  const message = server.message ?? (unrendered.join('. ') || undefined)

  function verify() {
    remove.reset()
    update.mutate({ posture: { verified: true } }, { onSuccess: onClose })
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (readOnly) return
    remove.reset()
    update.mutate(
      {
        ...(showAddress && { base_url: address.trim() || null }),
        ...(apiKey.trim() && { api_key: apiKey.trim() }),
        posture: postureBody(posture),
        enabled,
      },
      { onSuccess: onClose },
    )
  }

  return (
    <Dialog title={providerName(provider)} subtitle={kindLabels[provider.kind]} width="lg" onClose={onClose}>
      {readOnly && <ManagedNote />}
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-[18px] border-0 p-0">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            {showAddress && (
              <Field
                placeholder="https://api.example.com/v1"
                label="Address"
                type="url"
                value={address}
                onChange={(e) => setAddress(e.target.value)}
                error={server.fields.base_url}
              />
            )}
            {showKey && (
              <Field
                placeholder="Leave empty to keep the current key"
                label="API key"
                type="password"
                autoComplete="off"
                hint={provider.has_credentials ? 'A key is stored. Enter a new one to replace it' : 'No key stored'}
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                error={server.fields.api_key}
              />
            )}
          </div>
          <PostureFields
            values={posture}
            onChange={setPosture}
            errors={server.fields}
            local={provider.kind === 'ollama'}
          />
          <div className="flex flex-wrap items-center gap-3 text-[13px]">
            {provider.posture.verified_at ? (
              <span className="text-muted">Verified on {formatDate(provider.posture.verified_at)}</span>
            ) : (
              <span className="text-warning">Not verified yet</span>
            )}
            {!readOnly && !provider.posture.verified_at && (
              <Button size="sm" onClick={verify} disabled={update.isPending}>
                Mark as verified
              </Button>
            )}
          </div>
          <EnabledField checked={enabled} onChange={setEnabled} />
        </fieldset>
        <ConnectionTest test={test} />
        {message && <FormError message={message} />}
        <Footer>
          {!readOnly && (
            <DeleteButton
              noun="provider"
              consequence="Its models and credentials are removed. Routes that use them stop working."
              error={remove.isError ? server.message : undefined}
              pending={remove.isPending}
              onDelete={() => {
                update.reset()
                remove.mutate(undefined, { onSuccess: onClose })
              }}
            />
          )}
          <Button onClick={() => test.mutate(provider.id)} disabled={test.isPending}>
            Test connection
          </Button>
          {readOnly ? (
            <Button onClick={onClose}>Close window</Button>
          ) : (
            <Button type="submit" variant="primary" disabled={update.isPending}>
              Save changes
            </Button>
          )}
        </Footer>
      </form>
    </Dialog>
  )
}
