import { useState, type FormEvent } from 'react'
import { Dialog, Field } from '../../../shared/components'
import { useUpdateProvider, type Provider } from '../api'
import { formErrors, providerName } from '../format'
import { FormFooter } from './FormParts'

interface ProviderKeyDialogProps {
  provider: Provider
  /** Names of other apps that still share this provider (older setups). */
  sharedWith: string[]
  onClose: () => void
}

export function ProviderKeyDialog({ provider, sharedWith, onClose }: ProviderKeyDialogProps) {
  const update = useUpdateProvider(provider.id)
  const [apiKey, setApiKey] = useState('')
  const [local, setLocal] = useState<string>()
  const server = formErrors(update.error)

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
        <div role="status" className="rounded-[10px] bg-segment px-3.5 py-3 text-[13px] text-secondary">
          {sharedWith.length === 0
            ? 'This key is only used by this application.'
            : `This key is shared with ${sharedWith.join(', ')}. Use its own key first to change it for this application only.`}
        </div>
        <Field
          placeholder="Paste the new key"
          label="New API key"
          type="password"
          autoComplete="off"
          hint={provider.has_credentials ? 'The stored key is replaced' : 'No key is stored yet'}
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          error={local ?? server.fields.api_key}
        />
        <FormFooter submitLabel="Save key" pending={update.isPending} onCancel={onClose} message={server.message} />
      </form>
    </Dialog>
  )
}
