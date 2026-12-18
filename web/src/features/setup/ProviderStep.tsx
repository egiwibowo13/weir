import { useState, type FormEvent } from 'react'
import { ApiError, type Schemas } from '../../shared/api'
import { Button, FieldShell } from '../../shared/components'
import { cn } from '../../shared/cn'
import { useConnectProvider, type ProviderKind } from './api'
import { StepError, StepFooter, StepHeading } from './Step'

const providers: { kind: ProviderKind; name: string; note: string; field: string; placeholder: string }[] = [
  {
    kind: 'anthropic',
    name: 'Anthropic',
    note: 'Claude models in the cloud',
    field: 'Anthropic API key',
    placeholder: 'Paste your key',
  },
  { kind: 'openai', name: 'OpenAI', note: 'GPT models in the cloud', field: 'OpenAI API key', placeholder: 'Paste your key' },
  {
    kind: 'ollama',
    name: 'Ollama',
    note: 'Models on your own server',
    field: 'Ollama address',
    placeholder: 'http://localhost:11434',
  },
  {
    kind: 'openai_compatible',
    name: 'OpenAI compatible',
    note: 'OpenRouter, Together, vLLM and similar services',
    field: 'API key',
    placeholder: 'Paste your key',
  },
]

interface ProviderStepProps {
  /** The provider this wizard already connected. */
  connected: Schemas['Provider'] | null
  onConnected: (provider: Schemas['Provider']) => void
  onNext: () => void
}

export function ProviderStep({ connected, onConnected, onNext }: ProviderStepProps) {
  const [kind, setKind] = useState<ProviderKind>(connected?.kind ?? 'anthropic')
  const [value, setValue] = useState('')
  const [address, setAddress] = useState('')
  const [modelName, setModelName] = useState('')
  const connect = useConnectProvider(onConnected)
  const current = providers.find((item) => item.kind === kind) ?? providers[0]!
  const local = kind === 'ollama'
  const compatible = kind === 'openai_compatible'
  const id = connected?.kind === kind ? connected.id : undefined
  const fields = connect.error instanceof ApiError ? connect.error.fields : {}

  function pick(next: ProviderKind) {
    setKind(next)
    // A key never moves over to another provider.
    setValue('')
    setAddress('')
    connect.reset()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    const credential = value.trim()
    const baseUrl = compatible ? address.trim() : local ? credential : ''
    const apiKey = local ? '' : credential
    connect.mutate(
      {
        id,
        existing: connected?.kind === kind ? connected : undefined,
        kind,
        modelName: modelName.trim(),
        ...(baseUrl && { baseUrl }),
        ...(apiKey && { apiKey }),
      },
      { onSuccess: onNext },
    )
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <StepHeading title="Connect your first model provider">
        Your apps will reach models through Weir. You can add more providers later.
      </StepHeading>
      <fieldset className="m-0 grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-3 border-0 p-0">
        <legend className="sr-only">Provider</legend>
        {providers.map((item) => (
          <label
            key={item.kind}
            className={cn(
              'flex cursor-pointer flex-col gap-1.5 rounded-xl border-2 p-4 has-focus-visible:outline-2 has-focus-visible:outline-primary',
              kind === item.kind ? 'border-primary bg-primary-tint' : 'border-line bg-surface',
            )}
          >
            <input
              type="radio"
              name="provider"
              className="sr-only"
              checked={kind === item.kind}
              onChange={() => pick(item.kind)}
            />
            <span className="text-[15px] font-semibold">{item.name}</span>
            <span className="text-xs leading-normal text-muted">{item.note}</span>
          </label>
        ))}
      </fieldset>
      {compatible && (
        <FieldShell
          label="API address"
          hint="The base address of the service, for example https://openrouter.ai/api/v1"
          error={fields.base_url}
          size="lg"
        >
          {(control) => (
            <input
              {...control}
              className={cn(control.className, 'font-mono! text-[13px]!')}
              type="url"
              autoComplete="off"
              placeholder="https://api.example.com/v1"
              value={address}
              onChange={(event) => setAddress(event.target.value)}
              required={!id}
            />
          )}
        </FieldShell>
      )}
      <FieldShell
        label={current.field}
        hint={
          local
            ? undefined
            : compatible
              ? 'Leave it empty if the service needs no key. Stored encrypted on this server. Never shown in logs.'
              : 'Stored encrypted on this server. Never shown in logs.'
        }
        error={local ? fields.base_url : fields.api_key}
        size="lg"
      >
        {(control) => (
          <input
            {...control}
            className={cn(control.className, 'font-mono! text-[13px]!')}
            type={local ? 'url' : 'password'}
            autoComplete="off"
            // An API key is not a login. These keep password managers away.
            data-1p-ignore
            data-lpignore="true"
            data-bwignore
            data-form-type="other"
            placeholder={current.placeholder}
            value={value}
            onChange={(event) => setValue(event.target.value)}
            required={!id && !compatible}
          />
        )}
      </FieldShell>
      <FieldShell
        label="Model name"
        hint="The model your apps will use, as the provider names it."
        error={fields.provider_model ?? fields.slug}
        size="lg"
      >
        {(control) => (
          <input
            {...control}
            className={cn(control.className, 'font-mono! text-[13px]!')}
            type="text"
            autoComplete="off"
            placeholder="Type the model name"
            value={modelName}
            onChange={(event) => setModelName(event.target.value)}
            required
          />
        )}
      </FieldShell>
      <StepError error={connect.error} />
      <StepFooter
        start={
          // A provider may already be set in weir.yaml, so a failure does not stop setup.
          connect.isError && (
            <Button size="lg" onClick={onNext}>
              Skip for now
            </Button>
          )
        }
      >
        <Button type="submit" variant="primary" size="lg" disabled={connect.isPending}>
          Connect and continue
        </Button>
      </StepFooter>
    </form>
  )
}
