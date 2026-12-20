import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field, Select } from '../../../shared/components'
import { useCreateProvider, useTestProvider, type ProviderKind } from '../api'
import { formErrors, kindLabels, providerName, slugHint } from '../format'
import { ConnectionTest } from './ConnectionTest'
import { Footer, FormError } from './FormParts'
import { emptyPosture, postureBody, PostureFields } from './PostureFields'

const kindOptions = Object.entries(kindLabels).map(([value, label]) => ({ value, label }))

export function ConnectProviderDialog({ onClose }: { onClose: () => void }) {
  const create = useCreateProvider()
  const test = useTestProvider()
  const [kind, setKind] = useState<ProviderKind>('openai')
  const [name, setName] = useState<string>('openai')
  const [apiKey, setApiKey] = useState('')
  const [address, setAddress] = useState('')
  const [posture, setPosture] = useState(emptyPosture)

  const needsAddress = kind === 'ollama' || kind === 'openai_compatible'
  const server = formErrors(create.error)
  const provider = create.data

  function pick(next: ProviderKind) {
    // A name the person typed stays.
    if (name === kind) setName(next)
    setKind(next)
    // A key or address never moves over to another provider.
    setApiKey('')
    setAddress('')
    create.reset()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate(
      {
        slug: name.trim(),
        kind,
        ...(needsAddress && { base_url: address.trim() || null }),
        ...(kind !== 'ollama' && apiKey.trim() && { api_key: apiKey.trim() }),
        posture: postureBody(posture),
      },
      { onSuccess: (saved) => test.mutate(saved.id) },
    )
  }

  if (provider) {
    return (
      <Dialog title="Provider connected" width="lg" onClose={onClose}>
        <p className="m-0 text-sm">{providerName(provider)} is saved. Add a model so apps can use it.</p>
        <ConnectionTest test={test} />
        <Footer>
          <Button onClick={() => test.mutate(provider.id)} disabled={test.isPending}>
            Test connection
          </Button>
          <Button variant="primary" onClick={onClose}>
            Done
          </Button>
        </Footer>
      </Dialog>
    )
  }

  return (
    <Dialog title="Connect provider" width="lg" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            placeholder="Select a provider"
            label="Provider"
            value={kind}
            onValueChange={(value) => pick(value as ProviderKind)}
            options={kindOptions}
            error={server.fields.kind}
          />
          <Field
            placeholder="For example, OpenAI production"
            label="Name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            hint={slugHint}
            error={server.fields.slug}
          />
          {needsAddress && (
            <Field
              label="Address"
              type="url"
              placeholder={kind === 'ollama' ? 'http://localhost:11434' : 'https://host.example.com/v1'}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              error={server.fields.base_url}
            />
          )}
          {kind !== 'ollama' && (
            <Field
              placeholder="Paste your key"
              label="API key"
              type="password"
              autoComplete="off"
              hint={kind === 'openai_compatible' ? 'Leave empty if the server needs none' : undefined}
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              error={server.fields.api_key}
            />
          )}
        </div>
        <PostureFields values={posture} onChange={setPosture} errors={server.fields} local={kind === 'ollama'} />
        {server.message && <FormError message={server.message} />}
        <Footer>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={create.isPending}>
            Connect
          </Button>
        </Footer>
      </form>
    </Dialog>
  )
}
