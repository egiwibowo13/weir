import { useEffect, useState, type FormEvent, type Ref } from 'react'
import { ApiError, errorMessage } from '../../../shared/api'
import { Button, Card, Field, Select } from '../../../shared/components'
import { useCreateCustomDetector, useTestPattern, type Match, type NewCustomDetector } from '../api'

const maxPattern = 500

const classOptions = [
  { value: 'confidential', label: 'Confidential' },
  { value: 'restricted', label: 'Restricted' },
  { value: 'internal', label: 'Internal' },
]

/** The pattern has been still for this long before it is tried. */
const settle = 300

function useSettled<T>(value: T) {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), settle)
    return () => clearTimeout(timer)
  }, [value])
  return settled
}

interface Piece {
  text: string
  hit: boolean
}

/** Cuts the sample at the matches. Offsets from the server are UTF 8 bytes. */
export function pieces(sample: string, matches: Match[]): Piece[] {
  const bytes = new TextEncoder().encode(sample)
  const decoder = new TextDecoder()
  const out: Piece[] = []
  let at = 0
  for (const match of [...matches].sort((a, b) => a.start - b.start)) {
    if (match.start < at || match.end > bytes.length || match.end <= match.start) continue
    if (match.start > at) out.push({ text: decoder.decode(bytes.slice(at, match.start)), hit: false })
    out.push({ text: decoder.decode(bytes.slice(match.start, match.end)), hit: true })
    at = match.end
  }
  if (at < bytes.length) out.push({ text: decoder.decode(bytes.slice(at)), hit: false })
  return out
}

export function AddCustomPattern({ nameRef }: { nameRef?: Ref<HTMLInputElement> }) {
  const create = useCreateCustomDetector()
  const [name, setName] = useState('')
  const [pattern, setPattern] = useState('')
  const [dataClass, setDataClass] = useState<NewCustomDetector['data_class']>('confidential')
  const [sample, setSample] = useState('')
  const [formError, setFormError] = useState<{ name?: string; pattern?: string }>({})

  const tooLong = pattern.length > maxPattern
  const test = useTestPattern(useSettled(tooLong ? '' : pattern), useSettled(sample))
  const testing = pattern.trim() !== '' && sample !== '' && !tooLong
  const matches = testing && test.data ? test.data : []
  const testFields = test.error instanceof ApiError ? test.error.fields : {}
  const saveFields = create.error instanceof ApiError ? create.error.fields : {}

  function submit(event: FormEvent) {
    event.preventDefault()
    const next: { name?: string; pattern?: string } = {}
    if (name.trim() === '') next.name = 'Enter a name'
    if (pattern.trim() === '') next.pattern = 'Enter a pattern'
    else if (tooLong) next.pattern = `Use at most ${maxPattern} characters`
    setFormError(next)
    if (next.name || next.pattern) return
    create.mutate(
      { name: name.trim(), kind: 'pattern', pattern, data_class: dataClass },
      {
        onSuccess() {
          setName('')
          setPattern('')
          setSample('')
        },
      },
    )
  }

  const patternError = formError.pattern ?? saveFields.pattern ?? (testing ? testFields.pattern : undefined)
  const generalError = create.isError && !saveFields.name && !saveFields.pattern ? errorMessage(create.error) : undefined

  return (
    <Card title="Add custom pattern" padding="lg">
      <p className="-mt-2 m-0 text-[13px] text-muted">For identifiers only your company uses, like member or contract numbers</p>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-4">
          <Field
            placeholder="For example, Member number"
            label="Name"
            ref={nameRef}
            value={name}
            maxLength={80}
            onChange={(event) => setName(event.target.value)}
            error={formError.name ?? saveFields.name}
          />
          <Field
            placeholder="For example, MBR\d+"
            label="Pattern"
            value={pattern}
            spellCheck={false}
            autoComplete="off"
            hint="RE2 syntax, up to 500 characters"
            className="[&_input]:font-mono"
            onChange={(event) => setPattern(event.target.value)}
            error={patternError}
          />
          <Select
            placeholder="Select a data class"
            label="Data class"
            value={dataClass}
            options={classOptions}
            onValueChange={(value) => setDataClass(value as NewCustomDetector['data_class'])}
          />
        </div>
        <Field
          label="Test text"
          value={sample}
          maxLength={2000}
          placeholder="Paste a sentence that should match"
          hint="Used only to try the pattern. It is not saved."
          onChange={(event) => setSample(event.target.value)}
        />
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[10px] bg-page px-3.5 py-3">
          <span aria-live="polite" className="min-w-0 break-words text-[13px] text-secondary">
            {!testing ? (
              'Enter a pattern and a test text to see the matches'
            ) : test.isError ? (
              'The pattern cannot be tried yet'
            ) : (
              <>
                Test: “
                {pieces(sample, matches).map((piece, index) =>
                  piece.hit ? (
                    <mark key={index} className="rounded-[3px] bg-warning-soft px-[3px] text-warning">
                      {piece.text}
                    </mark>
                  ) : (
                    <span key={index}>{piece.text}</span>
                  ),
                )}
                ” · {matches.length === 1 ? '1 match' : `${matches.length} matches`}
              </>
            )}
          </span>
          <Button type="submit" variant="primary" disabled={create.isPending}>
            {create.isPending ? 'Saving…' : 'Save pattern'}
          </Button>
        </div>
        {generalError && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {generalError}
          </p>
        )}
      </form>
    </Card>
  )
}
