import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field, Select, type SelectOption } from '../../../shared/components'
import { useApplications, useDetectors, useProviders, useRoutes } from '../api'
import { actionOptions, applicationSlug, dataClassOptions, examples, nameError, scopeNote, type ActionId, type Example, type NewRule } from '../rules'
import { ChipList } from './ChipList'

interface AddRuleDialogProps {
  /** Names of the rules that exist, which a new name must not repeat. */
  taken: string[]
  onClose: () => void
  onAdd: (rule: NewRule) => void
}

const classPrefix = 'class:'
const detectionPrefix = 'detection:'

/** The first name of the form base that no rule has. */
function freeName(base: string, taken: string[]): string {
  if (!taken.includes(base)) return base
  for (let n = 2; n < 100; n++) if (!taken.includes(`${base}_${n}`)) return `${base}_${n}`
  return base
}

export function AddRuleDialog({ taken, onClose, onAdd }: AddRuleDialogProps) {
  const detectors = useDetectors()
  const providers = useProviders()
  const applications = useApplications()
  const routes = useRoutes()
  const [name, setName] = useState('')
  const [conditions, setConditions] = useState<string[]>([])
  const [provider, setProvider] = useState('')
  const [selectedApps, setSelectedApps] = useState<string[]>([])
  const [action, setAction] = useState<ActionId>('block')
  const [target, setTarget] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState<string>()

  const detectorName = (id: string) => detectors.data?.find((detector) => detector.detector_id === id)?.name ?? id
  const labelOf = (condition: string) =>
    condition.startsWith(classPrefix)
      ? `${dataClassOptions.find((option) => option.value === condition.slice(classPrefix.length))?.label ?? condition} data`
      : detectorName(condition.slice(detectionPrefix.length))

  const addable: SelectOption[] = [
    ...dataClassOptions
      .filter((option) => !conditions.includes(classPrefix + option.value))
      .map((option) => ({ value: classPrefix + option.value, label: `${option.label} data` })),
    ...(detectors.data ?? [])
      .filter((detector) => !conditions.includes(detectionPrefix + detector.detector_id))
      .map((detector) => ({ value: detectionPrefix + detector.detector_id, label: detector.name })),
  ]
  const providerOptions: SelectOption[] = [
    { value: '', label: 'Any provider' },
    ...(providers.data ?? []).map((item) => ({ value: item.slug, label: item.slug })),
  ]
  const applicationOptions: SelectOption[] = (applications.data ?? []).map((item) => ({
    value: applicationSlug(item.name),
    label: item.name,
  }))
  const appName = (slug: string) => applicationOptions.find((option) => option.value === slug)?.label ?? slug
  const routeOptions: SelectOption[] = [
    { value: '', label: 'Choose a route' },
    ...(routes.data ?? []).map((item) => ({ value: item.name, label: item.name })),
  ]

  const detections = conditions.filter((item) => item.startsWith(detectionPrefix)).map((item) => item.slice(detectionPrefix.length))
  const dataClasses = conditions.filter((item) => item.startsWith(classPrefix)).map((item) => item.slice(classPrefix.length))
  const chosen = actionOptions.find((option) => option.value === action)
  const what = [
    detections.length > 0 ? `has ${detections.map(detectorName).join(' or ')}` : '',
    dataClasses.length > 0 ? `is ${dataClasses.join(' or ')} data` : '',
  ].filter(Boolean)
  const plain =
    `In plain words: ${what.length > 0 ? `if a request ${what.join(' and ')}` : 'for every request'}` +
    `${provider ? `, sent to ${provider}` : ''}${selectedApps.length > 0 ? `, from ${selectedApps.map(appName).join(' or ')}` : ', from every application'}, ` +
    `${(chosen?.label ?? '').toLowerCase()}.`

  function pick(example: Example) {
    const known = new Set((detectors.data ?? []).map((detector) => detector.detector_id))
    const ids = (example.rule.detections ?? []).filter((id) => known.size === 0 || known.has(id))
    setName(freeName(example.rule.name, taken))
    setConditions([...(example.rule.dataClasses ?? []).map((id) => classPrefix + id), ...ids.map((id) => detectionPrefix + id)])
    setAction(example.rule.action)
    setMessage(example.rule.message ?? '')
    setTarget('')
    setError(undefined)
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    const problem = nameError(name.trim(), taken)
    if (problem) return setError(problem)
    if (action === 'route' && !target) return setError('Choose a route')
    setError(undefined)
    onAdd({
      name: name.trim(),
      detections,
      dataClasses,
      provider: provider || undefined,
      applications: selectedApps,
      action,
      target: action === 'route' ? target : undefined,
      message: action === 'block' && message.trim() ? message.trim() : undefined,
    })
  }

  return (
    <Dialog title="Add policy" width="lg" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div className="flex flex-col gap-1.5">
          <span className="text-[13px] font-medium">Start from an example</span>
          <div className="flex flex-wrap gap-2">
            {examples.map((example) => (
              <Button key={example.label} size="sm" onClick={() => pick(example)}>
                {example.label}
              </Button>
            ))}
          </div>
        </div>
        <Field
          label="Policy name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="no_health_data_to_openai"
          hint="Lower case letters, numbers and underscores"
          className="[&_input]:font-mono"
          error={error && !error.startsWith('Choose') ? error : undefined}
        />
        <div className="flex flex-col gap-1.5">
          <span className="text-[13px] font-medium">Applies to</span>
          <ChipList
            items={selectedApps.map((id) => ({ id, label: appName(id) }))}
            empty="All applications"
            addLabel="Add application"
            addOptions={applicationOptions.filter((option) => !selectedApps.includes(option.value))}
            onAdd={(id) => setSelectedApps([...selectedApps, id])}
            onRemove={(id) => setSelectedApps(selectedApps.filter((item) => item !== id))}
          />
          <span className="text-xs text-muted">Leave it empty to apply this policy to every application.</span>
          {applications.isError && <span className="text-xs text-muted">Applications could not be loaded</span>}
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-[13px] font-medium">When the request has</span>
          <ChipList
            items={conditions.map((id) => ({ id, label: labelOf(id) }))}
            empty="Anything, so this policy applies to every request"
            addLabel="When data contains"
            addOptions={addable}
            onAdd={(id) => setConditions([...conditions, id])}
            onRemove={(id) => setConditions(conditions.filter((item) => item !== id))}
          />
          {detectors.isError && <span className="text-xs text-muted">Detectors could not be loaded</span>}
        </div>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Select
            placeholder="Select a provider"
            label="Sent to provider"
            value={provider}
            onValueChange={(value) => setProvider(value)}
            options={providerOptions}
            hint={providers.isError ? 'Providers could not be loaded' : undefined}
          />
          <Select
            placeholder="Select an action"
            label="Then"
            value={action}
            onValueChange={(value) => setAction(value as ActionId)}
            options={actionOptions}
            hint={chosen?.hint}
          />
          {action === 'route' && (
            <Select
              placeholder="Select a route"
              label="Local route"
              value={target}
              onValueChange={(value) => setTarget(value)}
              options={routeOptions}
              error={error?.startsWith('Choose') ? error : undefined}
              hint={routes.isError ? 'Routes could not be loaded' : 'The model that receives the request'}
            />
          )}
        </div>
        {action === 'block' && (
          <Field
            placeholder="For example, Remove credentials and try again"
            label="Message to the app"
            hint="Shown to the app when the request is blocked"
            value={message}
            onChange={(e) => setMessage(e.target.value)}
          />
        )}
        <div className="rounded-[10px] bg-page px-3.5 py-3 text-[13px] leading-normal text-secondary">
          {plain}
          {scopeNote(action, detections.length > 0) && <span className="mt-1 block text-xs">{scopeNote(action, detections.length > 0)}</span>}
        </div>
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
