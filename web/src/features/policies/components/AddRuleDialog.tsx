import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field, Select, type SelectOption } from '../../../shared/components'
import { useApplications, useDetectors, useProviders, useRoutes } from '../api'
import { actionOptions, applicationSlug, nameError, type ActionId, type NewRule } from '../rules'

interface AddRuleDialogProps {
  /** Names of the rules that exist, which a new name must not repeat. */
  taken: string[]
  onClose: () => void
  onAdd: (rule: NewRule) => void
}

const anyRestricted = 'class:restricted'

export function AddRuleDialog({ taken, onClose, onAdd }: AddRuleDialogProps) {
  const detectors = useDetectors()
  const providers = useProviders()
  const applications = useApplications()
  const routes = useRoutes()
  const [name, setName] = useState('')
  const [when, setWhen] = useState(anyRestricted)
  const [provider, setProvider] = useState('')
  const [application, setApplication] = useState('')
  const [action, setAction] = useState<ActionId>('route')
  const [target, setTarget] = useState('')
  const [error, setError] = useState<string>()

  const detectorOptions: SelectOption[] = [
    { value: anyRestricted, label: 'Any Restricted data' },
    ...(detectors.data ?? []).map((detector) => ({ value: `detection:${detector.detector_id}`, label: detector.name })),
  ]
  const providerOptions: SelectOption[] = [
    { value: '', label: 'Any provider' },
    ...(providers.data ?? []).map((item) => ({ value: item.slug, label: item.slug })),
  ]
  const applicationOptions: SelectOption[] = [
    { value: '', label: 'All applications' },
    ...(applications.data ?? []).map((item) => ({ value: applicationSlug(item.name), label: item.name })),
  ]
  const routeOptions: SelectOption[] = [
    { value: '', label: 'Choose a route' },
    ...(routes.data ?? []).map((item) => ({ value: item.name, label: item.name })),
  ]

  const label = (options: SelectOption[], value: string) => options.find((option) => option.value === value)?.label ?? ''
  const actionLabel = actionOptions.find((option) => option.value === action)?.label ?? ''
  const plain =
    `In plain words: if a request ${provider ? `to ${provider} ` : ''}has ` +
    `${label(detectorOptions, when).toLowerCase()}${application ? ` from ${label(applicationOptions, application)}` : ''}, ` +
    `${actionLabel.toLowerCase()}.`

  function submit(event: FormEvent) {
    event.preventDefault()
    const problem = nameError(name.trim(), taken)
    if (problem) return setError(problem)
    if (action === 'route' && !target) return setError('Choose a route')
    setError(undefined)
    onAdd({
      name: name.trim(),
      detection: when.startsWith('detection:') ? when.slice('detection:'.length) : undefined,
      dataClass: when === anyRestricted ? 'restricted' : undefined,
      provider: provider || undefined,
      application: application || undefined,
      action,
      target: action === 'route' ? target : undefined,
    })
  }

  return (
    <Dialog title="Add rule" width="lg" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <Field
          label="Rule name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="no_health_data_to_openai"
          className="[&_input]:font-mono"
          error={error && !error.startsWith('Choose') ? error : undefined}
        />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            placeholder="Select a detector"
            label="When data contains"
            value={when}
            onValueChange={(value) => setWhen(value)}
            options={detectorOptions}
            hint={detectors.isError ? 'Detectors could not be loaded' : undefined}
          />
          <Select
            placeholder="Select a provider"
            label="And provider is"
            value={provider}
            onValueChange={(value) => setProvider(value)}
            options={providerOptions}
            hint={providers.isError ? 'Providers could not be loaded' : undefined}
          />
          <Select
            placeholder="Select applications"
            label="For applications"
            value={application}
            onValueChange={(value) => setApplication(value)}
            options={applicationOptions}
            hint={applications.isError ? 'Applications could not be loaded' : undefined}
          />
          <Select
            placeholder="Select an action"
            label="Then"
            value={action}
            onValueChange={(value) => setAction(value as ActionId)}
            options={actionOptions}
          />
          {action === 'route' && (
            <Select
              placeholder="Select a route"
              label="Local route"
              value={target}
              onValueChange={(value) => setTarget(value)}
              options={routeOptions}
              error={error?.startsWith('Choose') ? error : undefined}
              hint={routes.isError ? 'Routes could not be loaded' : undefined}
            />
          )}
        </div>
        <div className="rounded-[10px] bg-page px-3.5 py-3 text-[13px] leading-normal text-secondary">{plain}</div>
        <div className="flex justify-end gap-2.5">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary">
            Add to draft
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
