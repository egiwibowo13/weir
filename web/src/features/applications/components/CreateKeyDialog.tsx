import { useEffect, useRef, useState, type FormEvent } from 'react'
import { buttonClass, CodeBlock, Dialog, Field, Select } from '../../../shared/components'
import { useCreateKey, type Application, type CreatedApiKey, type NewApiKey } from '../api'
import { formErrors, limitError, parseLimit } from '../format'
import { FormFooter } from './FormParts'

const expiryOptions = [
  { value: '90', label: 'In 90 days' },
  { value: '30', label: 'In 30 days' },
  { value: '', label: 'Never' },
]

const example = (key: CreatedApiKey) => `from openai import OpenAI

client = OpenAI(
    base_url="https://weir.yourcompany.com/v1",
    api_key="${key.prefix}…"
)`

export function CreateKeyDialog({ application, onClose }: { application: Application; onClose: () => void }) {
  const create = useCreateKey(application.id)
  const [name, setName] = useState('')
  const [kind, setKind] = useState<NewApiKey['kind']>('live')
  const [days, setDays] = useState('90')
  const [rpm, setRpm] = useState('')
  const [local, setLocal] = useState<Record<string, string>>({})

  const server = formErrors(create.error)
  const errors = { ...server.fields, ...local }
  const created = create.data

  function submit(event: FormEvent) {
    event.preventDefault()
    const rpmLimit = parseLimit(rpm)
    const invalid: Record<string, string> = {}
    if (!name.trim()) invalid.name = 'Enter a name'
    if (rpmLimit === undefined) invalid.rpm_limit = limitError
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return
    const expires = days ? new Date(Date.now() + Number(days) * 24 * 60 * 60 * 1000).toISOString() : null
    create.mutate({ name: name.trim(), kind, rpm_limit: rpmLimit, expires_at: expires })
  }

  return (
    <Dialog
      title={created ? 'Your new key' : 'Create API key'}
      subtitle={created ? `${created.name} · ${application.name}` : `For ${application.name}`}
      onClose={onClose}
      // The answer holds the only copy of the key, so it must not get lost.
      dismiss={create.isPending ? 'none' : created ? 'button' : 'any'}
    >
      {created ? (
        <NewKey created={created} onDone={onClose} />
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-5">
          <Field
            placeholder="For example, Production"
            label="Key name"
            hint="Helps you tell keys apart in Usage and Activity"
            value={name}
            onChange={(e) => setName(e.target.value)}
            error={errors.name}
          />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Select
              placeholder="Select a type"
              label="Type"
              value={kind}
              onValueChange={(value) => setKind(value as NewApiKey['kind'])}
              options={[
                { value: 'live', label: 'Live' },
                { value: 'test', label: 'Test' },
              ]}
              error={errors.kind}
            />
            <Select
              placeholder="Select an expiry"
              label="Expires"
              value={days}
              onValueChange={(value) => setDays(value)}
              options={expiryOptions}
              error={errors.expires_at}
            />
            <Field
              label="Rate limit"
              placeholder="Same as application"
              hint="Requests per minute"
              inputMode="numeric"
              value={rpm}
              onChange={(e) => setRpm(e.target.value)}
              error={errors.rpm_limit}
            />
          </div>
          <FormFooter
            submitLabel="Create key"
            pending={create.isPending}
            cancelDisabled={create.isPending}
            onCancel={onClose}
            message={server.message}
          />
        </form>
      )}
    </Dialog>
  )
}

/** The only time the key is shown. */
export function NewKey({ created, onDone }: { created: CreatedApiKey; onDone: () => void }) {
  const [copy, setCopy] = useState<'idle' | 'copied' | 'failed'>('idle')
  const copyButton = useRef<HTMLButtonElement>(null)

  // The form that had the focus is gone.
  useEffect(() => copyButton.current?.focus(), [])

  async function copyKey() {
    try {
      // Missing on pages served over plain HTTP from another host.
      await navigator.clipboard.writeText(created.key)
      setCopy('copied')
    } catch {
      setCopy('failed')
    }
  }

  return (
    <div className="flex flex-col gap-[18px]">
      <div role="alert" className="flex gap-2.5 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[13px] leading-normal text-[#7a3e00]">
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" aria-hidden="true" className="mt-px flex-none">
          <path d="M9 2l7.5 13h-15L9 2z" stroke="#9A4B00" strokeWidth="1.5" strokeLinejoin="round" />
          <path d="M9 7.5v3.5M9 13v.5" stroke="#9A4B00" strokeWidth="1.5" strokeLinecap="round" />
        </svg>
        <span>Copy it now. For your safety, Weir will not show this key again.</span>
      </div>
      <div className="flex items-stretch gap-2">
        <code className="flex min-h-11 min-w-0 flex-auto items-center overflow-x-auto rounded-lg border border-input bg-page px-3 font-mono text-[13px] whitespace-nowrap">
          {created.key}
        </code>
        <button
          ref={copyButton}
          type="button"
          onClick={copyKey}
          className="h-11 rounded-lg border-0 bg-ink px-4 text-sm font-medium text-white"
        >
          {copy === 'copied' ? 'Copied' : 'Copy'}
        </button>
      </div>
      {copy === 'failed' && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          Copy failed. Select the key and copy it yourself
        </p>
      )}
      <div className="flex flex-col gap-2">
        <span className="text-[13px] font-medium">Use it like any OpenAI key</span>
        <CodeBlock label="Python example" code={example(created)} />
      </div>
      <div className="flex justify-end">
        <button type="button" onClick={onDone} className={buttonClass('primary')}>
          Done
        </button>
      </div>
    </div>
  )
}
