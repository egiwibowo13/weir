import { useState, type FormEvent } from 'react'
import { Dialog, Field, ModeCards, Select, type PrivacyMode } from '../../../shared/components'
import { useConnectApplication, type Application, type Provider } from '../api'
import { formErrors, kindLabels } from '../format'
import { NewKey } from './CreateKeyDialog'
import { FormFooter } from './FormParts'

interface NewApplicationDialogProps {
  onClose: () => void
  /** Called when the key has been seen and the dialog is done. */
  onCreated: (application: Application) => void
}

type Kind = Provider['kind']

const kindOptions = (Object.keys(kindLabels) as Kind[]).map((value) => ({ value, label: kindLabels[value] }))

export function NewApplicationDialog({ onClose, onCreated }: NewApplicationDialogProps) {
  const create = useConnectApplication()
  const [name, setName] = useState('')
  const [kind, setKind] = useState<Kind>('anthropic')
  const [apiKey, setApiKey] = useState('')
  const [address, setAddress] = useState('')
  const [model, setModel] = useState('')
  const [mode, setMode] = useState<PrivacyMode>('balanced')
  const [local, setLocal] = useState<Record<string, string>>({})

  const server = formErrors(create.error)
  const errors = { ...server.fields, ...local }
  const created = create.data
  const isLocal = kind === 'ollama'
  const compatible = kind === 'openai_compatible'
  const needsAddress = isLocal || compatible
  const needsKey = !isLocal && !compatible

  function pick(next: Kind) {
    setKind(next)
    // A key never moves over to another provider.
    setApiKey('')
    setAddress('')
    setLocal({})
    create.reset()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    const invalid: Record<string, string> = {}
    if (!name.trim()) invalid.application_name = 'Enter a name'
    if (needsKey && !apiKey.trim()) invalid.api_key = 'Enter the API key'
    if (needsAddress && !address.trim()) invalid.base_url = 'Enter the address'
    if (!model.trim()) invalid.model = 'Enter a model name'
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return
    create.mutate({
      application_name: name.trim(),
      provider_kind: kind,
      model: model.trim(),
      mode,
      ...(needsAddress && { base_url: address.trim() }),
      ...(!isLocal && apiKey.trim() && { api_key: apiKey.trim() }),
    })
  }

  return (
    <Dialog
      title={created ? 'Your new key' : 'New application'}
      subtitle={created ? `${created.key.name} · ${created.application.name}` : undefined}
      width="lg"
      onClose={onClose}
      // The answer holds the only copy of the key, so it must not get lost.
      dismiss={create.isPending ? 'none' : created ? 'button' : 'any'}
    >
      {created ? (
        <div className="flex flex-col gap-[18px]">
          <p role="status" className="m-0 text-[13px] text-secondary">
            Weir set up a provider and a model for this application.
          </p>
          <NewKey created={created.key} onDone={() => onCreated(created.application)} />
        </div>
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
          <Field
            placeholder="For example, Support Copilot"
            label="Name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            error={errors.application_name ?? errors.name}
          />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Select
              placeholder="Select a provider"
              label="Provider"
              value={kind}
              onValueChange={(value) => pick(value as Kind)}
              options={kindOptions}
              error={errors.provider_kind}
            />
            <Field
              placeholder="The name your provider uses"
              label="Model name"
              hint="As the provider names it"
              value={model}
              onChange={(e) => setModel(e.target.value)}
              error={errors.model}
            />
          </div>
          {needsAddress && (
            <Field
              placeholder="https://api.example.com/v1"
              label="API address"
              type="url"
              autoComplete="off"
              hint={isLocal ? 'For example http://localhost:11434' : 'For example https://openrouter.ai/api/v1'}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              error={errors.base_url}
            />
          )}
          {!isLocal && (
            <Field
              placeholder="Paste your key"
              label="API key"
              type="password"
              autoComplete="off"
              hint={
                compatible
                  ? 'Leave it empty if the service needs no key. Stored encrypted. Only this application uses it.'
                  : 'Stored encrypted. Only this application uses it.'
              }
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              error={errors.api_key}
            />
          )}
          <ModeCards label="Privacy mode" value={mode} onChange={setMode} error={errors.mode} />
          <span className="text-xs text-muted">
            Weir adds a provider, a model and a first key. You can change all of it on the application page.
          </span>
          <FormFooter submitLabel="Create application" pending={create.isPending} onCancel={onClose} message={server.message} />
        </form>
      )}
    </Dialog>
  )
}
