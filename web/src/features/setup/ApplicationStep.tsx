import { useState, type FormEvent } from 'react'
import { ApiError } from '../../shared/api'
import { Button, Field } from '../../shared/components'
import { cn } from '../../shared/cn'
import { useCreateApplication, type CreatedApplication, type Mode } from './api'
import { StepError, StepFooter, StepHeading } from './Step'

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

interface ApplicationStepProps {
  application: CreatedApplication | null
  onSaved: (application: CreatedApplication) => void
  onBack: () => void
  onNext: () => void
}

export function ApplicationStep({ application, onSaved, onBack, onNext }: ApplicationStepProps) {
  const [name, setName] = useState(application?.name ?? '')
  const [mode, setMode] = useState<Mode>(application?.mode ?? 'monitor')
  const create = useCreateApplication(application, onSaved, onNext)
  const fields = create.error instanceof ApiError ? create.error.fields : {}

  function submit(event: FormEvent) {
    event.preventDefault()
    create.mutate({ name: name.trim(), mode })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <StepHeading title="Create your first application">
        An application is one app or service that will call AI through Weir.
      </StepHeading>
      <Field
        label="Application name"
        size="lg"
        placeholder="Support Copilot"
        value={name}
        onChange={(event) => setName(event.target.value)}
        error={fields.name}
        required
      />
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
      <StepError error={create.error} />
      <StepFooter
        start={
          <Button size="lg" onClick={onBack} disabled={create.isPending}>
            Back
          </Button>
        }
      >
        <Button type="submit" variant="primary" size="lg" disabled={create.isPending}>
          Create and get a key
        </Button>
      </StepFooter>
    </form>
  )
}
