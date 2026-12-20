import { useState } from 'react'
import { Button, DataClassChip, DecisionChip, Select, Textarea } from '../../../shared/components'
import { errorMessage } from '../../../shared/api'
import { useApplications, useSimulate } from '../api'

const samples = [
  {
    id: 'contact',
    label: 'Contact details',
    text: 'Hi, I am Rina Wulandari, email rina@contoh.co.id, phone 0812 3456 7890. Please summarize my ticket.',
  },
  {
    id: 'nik',
    label: 'With NIK',
    text: 'Hi, I am Rina Wulandari, NIK 3174051289010003, email rina@contoh.co.id. Please summarize my insurance claim.',
  },
]

const tokenPattern = /(<<[A-Za-z0-9_]+>>|\[[A-Z0-9_]+\])/

/** Marks the tokens and type labels that replaced detected values. */
function Marked({ text }: { text: string }) {
  return (
    <>
      {text.split(tokenPattern).map((part, position) =>
        position % 2 === 1 ? (
          <mark key={position} className="rounded bg-primary-soft px-1 py-px font-mono text-xs text-primary">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </>
  )
}

export function Simulator({ unsaved }: { unsaved: boolean }) {
  const applications = useApplications()
  const simulate = useSimulate()
  const [sample, setSample] = useState(samples[0]?.id ?? '')
  const [text, setText] = useState(samples[0]?.text ?? '')
  const [chosen, setChosen] = useState('')
  const options = applications.data ?? []
  const application = chosen || options[0]?.id || ''
  const result = simulate.data

  return (
    <div className="flex min-w-0 flex-col gap-3.5">
      <div className="flex flex-col gap-1">
        <p className="m-0 text-[13px] text-muted">
          Paste sample text to see what Weir would do. Nothing is sent to a model.
        </p>
        <p className={unsaved ? 'm-0 text-[13px] text-warning' : 'm-0 text-[13px] text-muted'}>
          {unsaved
            ? 'You have unsaved changes. This test uses the last saved draft, or the live policies if there is none.'
            : 'This test uses your saved draft, or the live policies if there is none.'}
        </p>
      </div>
      <div role="group" aria-label="Sample" className="flex flex-wrap gap-1.5">
        {samples.map((item) => (
          <button
            key={item.id}
            type="button"
            aria-pressed={sample === item.id}
            onClick={() => {
              setSample(item.id)
              setText(item.text)
              simulate.reset()
            }}
            className={
              sample === item.id
                ? 'h-8 rounded-full border border-ink bg-ink px-3 text-xs text-white'
                : 'h-8 rounded-full border border-input bg-surface px-3 text-xs text-secondary'
            }
          >
            {item.label}
          </button>
        ))}
      </div>
      <label htmlFor="sample" className="text-[13px] font-medium">
        Sample prompt
      </label>
      <Textarea
        id="sample"
        placeholder="Paste a sample message to test your policies"
        rows={3}
        value={text}
        onChange={(event) => {
          setText(event.target.value)
          setSample('')
        }}
        className="resize-y text-[13px] leading-normal"
      />
      <div className="flex flex-wrap items-end gap-2.5">
        <Select
          placeholder="Select an application"
          label="As app"
          value={application}
          onValueChange={(value) => setChosen(value)}
          options={options.map((item) => ({ value: item.id, label: item.name }))}
          disabled={options.length === 0}
        />
        <Button
          variant="primary"
          disabled={!application || !text.trim() || simulate.isPending}
          onClick={() => simulate.mutate({ application_id: application, text })}
        >
          Run test
        </Button>
      </div>
      {!applications.isPending && options.length === 0 && (
        <p className="m-0 text-[13px] text-muted">Create an application to run a test.</p>
      )}
      {simulate.isError && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {errorMessage(simulate.error)}
        </p>
      )}
      {result && (
        <div aria-label="Test result" className="flex flex-col gap-3 border-t border-line-soft pt-3.5">
          <div className="flex flex-wrap gap-5 text-[13px]">
            <div className="flex flex-col gap-1">
              <span className="text-muted">Data class</span>
              <DataClassChip value={result.data_class} />
            </div>
            <div className="flex flex-col gap-1">
              <span className="text-muted">Decision</span>
              <DecisionChip value={result.decision} />
            </div>
            <div className="flex flex-col gap-1">
              <span className="text-muted">Matched policy</span>
              <span className="font-mono font-medium">
                {result.matched_rules.length > 0 ? result.matched_rules.join(', ') : 'Mode defaults'}
              </span>
            </div>
          </div>
          {result.detections.length > 0 && (
            <p className="m-0 text-[13px] text-secondary">
              Found{' '}
              {result.detections.map((item) => `${item.count} ${item.type}`).join(', ')}
            </p>
          )}
          {result.transformed_text !== null ? (
            <div className="flex flex-col gap-1.5">
              <span className="text-xs font-semibold uppercase tracking-[0.8px] text-muted">
                {result.target_model ? `What ${result.target_model} receives` : 'What the model receives'}
              </span>
              <div className="whitespace-pre-wrap rounded-lg bg-page p-3 text-[13px] leading-[1.7]">
                <Marked text={result.transformed_text} />
              </div>
            </div>
          ) : (
            <p className="m-0 text-[13px] text-secondary">Nothing is sent. The request is blocked.</p>
          )}
        </div>
      )}
    </div>
  )
}
