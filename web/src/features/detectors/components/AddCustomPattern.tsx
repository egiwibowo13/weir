import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, errorMessage } from '../../../shared/api'
import { Button, Dialog, Field, FieldShell, SegmentedControl, Select, Textarea } from '../../../shared/components'
import { useCreateCustomDetector, useTestDetector, type Match, type NewCustomDetector, type Source } from '../api'

const maxPattern = 500
const maxWords = 1000
const maxWord = 100

const classOptions = [
  { value: 'confidential', label: 'Confidential' },
  { value: 'restricted', label: 'Restricted' },
  { value: 'internal', label: 'Internal' },
]

type Kind = 'pattern' | 'dictionary'

const kindOptions = [
  { value: 'pattern', label: 'Pattern' },
  { value: 'dictionary', label: 'Word list' },
] as const

interface Example {
  name: string
  kind: Kind
  /** The pattern, or the words one per line. */
  value: string
  sample: string
}

/** Starting points. Picking one fills the form, and everything can still be edited. */
const examples: Example[] = [
  { name: 'Member number', kind: 'pattern', value: '\\bMBR\\d{10}\\b', sample: 'Please check member MBR2024018233 and MBR2023000417, but not MBR24.' },
  { name: 'Invoice number', kind: 'pattern', value: '\\bINV/\\d{4}/\\d{5}\\b', sample: 'Invoice INV/2026/00412 is paid and INV/2019/00001 is archived, but INV/26/1 is not valid.' },
  { name: 'Employee ID', kind: 'pattern', value: '\\bEMP\\d{6}\\b', sample: 'Employee EMP004512 moved to a new team, EMP12 is a typo.' },
  { name: 'Project names', kind: 'dictionary', value: 'Project Atlas\nProject Orion\nProject Helios', sample: 'Notes about project atlas and Project Orion, not Project Mars.' },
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

/** One word per line. Empty lines are left out. */
export function wordsOf(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
}

export function AddCustomPattern({ onClose }: { onClose: () => void }) {
  const create = useCreateCustomDetector()
  const [kind, setKind] = useState<Kind>('pattern')
  const [name, setName] = useState('')
  const [pattern, setPattern] = useState('')
  const [wordText, setWordText] = useState('')
  const [dataClass, setDataClass] = useState<NewCustomDetector['data_class']>('confidential')
  const [sample, setSample] = useState('')
  const [formError, setFormError] = useState<{ name?: string; value?: string }>({})

  const words = wordsOf(wordText)
  const isPattern = kind === 'pattern'
  const tooLong = isPattern ? pattern.length > maxPattern : words.length > maxWords || words.some((word) => word.length > maxWord)
  const filled = isPattern ? pattern.trim() !== '' : words.length > 0
  const source: Source | null = filled && !tooLong ? (isPattern ? { pattern } : { words }) : null
  const test = useTestDetector(useSettled(source), useSettled(sample))
  const testing = source !== null && sample !== ''
  const matches = testing && test.data ? test.data : []
  const testFields = test.error instanceof ApiError ? test.error.fields : {}
  const saveFields = create.error instanceof ApiError ? create.error.fields : {}

  function pick(example: Example) {
    setKind(example.kind)
    setName(example.name)
    if (example.kind === 'pattern') setPattern(example.value)
    else setWordText(example.value)
    setSample(example.sample)
    setFormError({})
    create.reset()
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    const next: { name?: string; value?: string } = {}
    if (name.trim() === '') next.name = 'Enter a name'
    if (!filled) next.value = isPattern ? 'Enter a pattern' : 'Enter at least one word'
    else if (tooLong) next.value = isPattern ? `Use at most ${maxPattern} characters` : `Use at most ${maxWords} words of ${maxWord} characters`
    setFormError(next)
    if (next.name || next.value) return
    create.mutate(
      isPattern
        ? { name: name.trim(), kind, pattern, data_class: dataClass }
        : { name: name.trim(), kind, words, data_class: dataClass },
      { onSuccess: onClose },
    )
  }

  const valueError =
    formError.value ??
    (isPattern ? saveFields.pattern : saveFields.words) ??
    (testing ? (isPattern ? testFields.pattern : testFields.words) : undefined)
  const generalError =
    create.isError && !saveFields.name && !saveFields.pattern && !saveFields.words ? errorMessage(create.error) : undefined

  return (
    <Dialog title="Add custom detector" width="lg" onClose={onClose}>
      <p className="-mt-2 m-0 text-[13px] text-muted">For identifiers and terms only your company uses, like member numbers or project names</p>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1.5">
          <span className="text-[13px] font-medium">Start from an example</span>
          <div className="flex flex-wrap gap-2">
            {examples.map((example) => (
              <Button key={example.name} size="sm" onClick={() => pick(example)}>
                {example.name}
              </Button>
            ))}
          </div>
        </div>
        <SegmentedControl label="Detector type" size="sm" options={kindOptions} value={kind} onChange={setKind} />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            placeholder="For example, Member number"
            label="Name"
            value={name}
            maxLength={80}
            onChange={(event) => setName(event.target.value)}
            error={formError.name ?? saveFields.name}
          />
          <Select
            placeholder="Select a data class"
            label="Data class"
            value={dataClass}
            options={classOptions}
            onValueChange={(value) => setDataClass(value as NewCustomDetector['data_class'])}
          />
          {isPattern ? (
            <FieldShell
              label="Pattern"
              className="sm:col-span-2"
              hint={`RE2 syntax. ${pattern.length} of ${maxPattern} characters`}
              error={valueError}
            >
              {(control) => (
                <Textarea
                  {...control}
                  rows={3}
                  value={pattern}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder="For example, MBR\d+"
                  className="font-mono"
                  onChange={(event) => setPattern(event.target.value)}
                />
              )}
            </FieldShell>
          ) : (
            <FieldShell
              label="Words"
              className="sm:col-span-2"
              hint={`One word or phrase per line. ${words.length} of ${maxWords} words. Capital letters do not matter.`}
              error={valueError}
            >
              {(control) => (
                <Textarea
                  {...control}
                  rows={4}
                  value={wordText}
                  spellCheck={false}
                  autoComplete="off"
                  placeholder={'Project Atlas\nProject Orion'}
                  onChange={(event) => setWordText(event.target.value)}
                />
              )}
            </FieldShell>
          )}
        </div>
        <FieldShell label="Test text" hint="Used only to try the detector. It is not saved.">
          {(control) => (
            <Textarea
              {...control}
              rows={3}
              value={sample}
              maxLength={2000}
              placeholder="Paste a sentence that should match"
              onChange={(event) => setSample(event.target.value)}
            />
          )}
        </FieldShell>
        <div className="rounded-[10px] bg-page px-3.5 py-3">
          <span aria-live="polite" className="min-w-0 break-words text-[13px] text-secondary">
            {!testing ? (
              isPattern ? (
                'Enter a pattern and a test text to see the matches'
              ) : (
                'Enter words and a test text to see the matches'
              )
            ) : test.isError ? (
              'This cannot be tried yet'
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
        </div>
        {generalError && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {generalError}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2.5">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={create.isPending}>
            {create.isPending ? 'Saving…' : 'Save detector'}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
