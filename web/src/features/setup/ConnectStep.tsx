import { useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ApiError, type Schemas } from '../../shared/api'
import { Button, buttonClass, Field, FieldShell } from '../../shared/components'
import { cn } from '../../shared/cn'
import { paths } from '../../shared/paths'
import { useConnect, type Connection, type Mode, type ProviderKind } from './api'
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

const modes: { value: Mode; name: string; note: string; recommended?: boolean }[] = [
  {
    value: 'monitor',
    name: 'Monitor first',
    note: 'See what Weir would catch for a week before it changes anything',
    recommended: true,
  },
  { value: 'balanced', name: 'Balanced', note: 'Mask personal data and keep restricted data local' },
  { value: 'strict', name: 'Strict', note: 'Block anything Weir cannot check with confidence' },
]

/** The route name the server gives the application: its name as a slug. */
function routeName(name: string) {
  return (
    name
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '') || 'your-application'
  )
}

interface ConnectStepProps {
  /** A provider that exists already, for a wizard that stopped before the connection. */
  existing: Schemas['Provider'] | null
  onConnected: (connection: Connection, typedKey: boolean) => void
}

export function ConnectStep({ existing, onConnected }: ConnectStepProps) {
  const [kind, setKind] = useState<ProviderKind>(existing?.kind ?? 'anthropic')
  const [value, setValue] = useState('')
  const [address, setAddress] = useState('')
  const [model, setModel] = useState('')
  const [name, setName] = useState('')
  const [mode, setMode] = useState<Mode>('monitor')
  const typedKey = useRef(false)
  const connect = useConnect((connection) => onConnected(connection, typedKey.current))
  const current = providers.find((item) => item.kind === kind) ?? providers[0]!
  const local = kind === 'ollama'
  const compatible = kind === 'openai_compatible'
  const reuse = existing?.kind === kind ? existing : null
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
    typedKey.current = Boolean(apiKey) && !reuse
    connect.mutate({
      applicationName: name.trim(),
      model: model.trim(),
      mode,
      kind,
      ...(reuse && { providerId: reuse.id }),
      ...(!reuse && baseUrl && { baseUrl }),
      ...(!reuse && apiKey && { apiKey }),
    })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <StepHeading title="Connect an app">
        Your app reaches models through Weir. Name it, connect a provider and choose a model.
      </StepHeading>
      <Field
        label="Application name"
        size="lg"
        placeholder="Support Copilot"
        value={name}
        onChange={(event) => setName(event.target.value)}
        error={fields.application_name}
        required
      />
      <fieldset className="m-0 grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-3 border-0 p-0">
        <legend className="mb-2.5 p-0 text-[13px] font-medium">Provider</legend>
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
      {reuse ? (
        <p role="status" className="m-0 rounded-[10px] bg-segment px-4 py-3 text-[13px] text-secondary">
          Weir already has this provider. Its saved credentials are kept.
        </p>
      ) : (
        <>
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
                  required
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
                required={!compatible}
              />
            )}
          </FieldShell>
        </>
      )}
      <FieldShell
        label="Model name"
        hint="The model your app will use, as the provider names it."
        error={fields.model}
        size="lg"
      >
        {(control) => (
          <input
            {...control}
            className={cn(control.className, 'font-mono! text-[13px]!')}
            type="text"
            autoComplete="off"
            placeholder="Type the model name"
            value={model}
            onChange={(event) => setModel(event.target.value)}
            required
          />
        )}
      </FieldShell>

      <details className="rounded-xl border border-line px-4 py-3">
        <summary className="cursor-pointer text-[13px] font-medium">Advanced defaults</summary>
        <div className="mt-4 flex flex-col gap-4">
          <dl className="m-0 grid grid-cols-1 gap-x-4 gap-y-2 text-[13px] sm:grid-cols-[140px_1fr]">
            <dt className="text-muted">Data class limit</dt>
            <dd className="m-0">Internal. The model may receive data up to this class.</dd>
            <dt className="text-muted">Route</dt>
            <dd className="m-0">
              <span className="font-mono">{routeName(name)}</span>, with this model and no fallback.
            </dd>
          </dl>
          <fieldset className="m-0 flex flex-col gap-2.5 border-0 p-0">
            <legend className="mb-2.5 p-0 text-[13px] font-medium">How careful should Weir be?</legend>
            {modes.map((item) => (
              <label
                key={item.value}
                className={cn(
                  'flex cursor-pointer flex-col gap-1 rounded-xl px-4 py-3.5 has-focus-visible:outline-2 has-focus-visible:outline-primary',
                  mode === item.value ? 'border-2 border-primary bg-primary-tint' : 'border border-line',
                )}
              >
                <input
                  type="radio"
                  name="mode"
                  className="sr-only"
                  checked={mode === item.value}
                  onChange={() => setMode(item.value)}
                />
                <span className="text-sm font-semibold">
                  {item.name}
                  {item.recommended && <span className="ml-1 text-xs font-medium text-primary">Recommended</span>}
                </span>
                <span className="text-[13px] text-secondary">{item.note}</span>
              </label>
            ))}
          </fieldset>
          <p className="m-0 text-xs text-muted">You can change all of this later on the application page.</p>
        </div>
      </details>

      <StepError error={connect.error} />
      <StepFooter
        start={
          // A provider may already be set in weir.yaml, so a failure does not stop setup.
          connect.isError && (
            <Link to={paths.overview} className={buttonClass('secondary', 'lg')}>
              Skip for now
            </Link>
          )
        }
      >
        <Button type="submit" variant="primary" size="lg" disabled={connect.isPending}>
          Connect and get a key
        </Button>
      </StepFooter>
    </form>
  )
}
