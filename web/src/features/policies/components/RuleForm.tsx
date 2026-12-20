import { Button, Field, Select, type SelectOption } from '../../../shared/components'
import { useApplications, useDetectors, useProviders, useRoutes } from '../api'
import { actionOptions, applicationSlug, dataClassOptions, scopeNote, setAction, setField, type ActionId, type Rule } from '../rules'
import { ChipList } from './ChipList'

interface RuleFormProps {
  rule: Rule
  index: number
  text: string
  onText: (text: string) => void
  onRemove: () => void
  readOnly: boolean
}

const heading = 'text-xs font-semibold uppercase tracking-[0.8px] text-muted'

/** Options of a one value condition. A rule written by hand may list several, and that stays visible. */
function singleOptions(any: string, items: SelectOption[], current: string[]): { options: SelectOption[]; value: string } {
  const options: SelectOption[] = [{ value: '', label: any }, ...items]
  if (current.length === 0) return { options, value: '' }
  if (current.length === 1 && options.some((option) => option.value === current[0])) return { options, value: current[0] as string }
  const joined = current.join(', ')
  return { options: [...options, { value: joined, label: current.length === 1 ? joined : `Several: ${joined}` }], value: joined }
}

/** The Visual editor of one rule. Every change is written into the YAML text. */
export function RuleForm({ rule, index, text, onText, onRemove, readOnly }: RuleFormProps) {
  const detectors = useDetectors()
  const routes = useRoutes()
  const providers = useProviders()
  const applications = useApplications()

  const nameOf = (id: string) => detectors.data?.find((detector) => detector.detector_id === id)?.name ?? id
  const classLabel = (id: string) => dataClassOptions.find((option) => option.value === id)?.label ?? id
  const set = (path: string[], value: string[]) => onText(setField(text, index, path, value))

  const addableDetectors: SelectOption[] = (detectors.data ?? [])
    .filter((detector) => !rule.detections.includes(detector.detector_id))
    .map((detector) => ({ value: detector.detector_id, label: detector.name }))
  const addableClasses = dataClassOptions.filter((option) => !rule.dataClasses.includes(option.value))

  const routeOptions: SelectOption[] = [{ value: '', label: 'Choose a route' }]
  for (const route of routes.data ?? []) routeOptions.push({ value: route.name, label: route.name })
  if (rule.target && !routeOptions.some((option) => option.value === rule.target)) {
    routeOptions.push({ value: rule.target, label: rule.target })
  }
  // An action outside the list stays visible, so that it is not lost when saving.
  const actions = actionOptions.some((option) => option.value === rule.action)
    ? actionOptions
    : [...actionOptions, { value: rule.action as ActionId, label: rule.action || 'No action', hint: '' }]
  const hint = actions.find((option) => option.value === rule.action)?.hint

  const appName = (slug: string) => applications.data?.find((item) => applicationSlug(item.name) === slug)?.name ?? slug
  const addableApps: SelectOption[] = (applications.data ?? [])
    .map((item) => ({ value: applicationSlug(item.name), label: item.name }))
    .filter((option) => !rule.applications.includes(option.value))
  const provider = singleOptions(
    'Any provider',
    (providers.data ?? []).map((item) => ({ value: item.slug, label: item.slug })),
    rule.providers,
  )

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <span className={heading}>Applies to</span>
        <ChipList
          items={rule.applications.map((id) => ({ id, label: appName(id) }))}
          empty="All applications"
          addLabel="Add application"
          addOptions={addableApps}
          readOnly={readOnly}
          onAdd={(id) => set(['when', 'application'], [...rule.applications, id])}
          onRemove={(id) =>
            set(
              ['when', 'application'],
              rule.applications.filter((item) => item !== id),
            )
          }
        />
        <span className="text-xs text-muted">Leave it empty to apply this policy to every application.</span>
        {applications.isError && <span className="text-xs text-muted">Applications could not be loaded</span>}
      </div>

      <div className="flex flex-col gap-2">
        <span className={heading}>When the request has these detections</span>
        <ChipList
          items={rule.detections.map((id) => ({ id, label: nameOf(id) }))}
          empty="Any detection"
          addLabel="Add detector"
          addOptions={addableDetectors}
          readOnly={readOnly}
          onAdd={(id) => set(['when', 'detection'], [...rule.detections, id])}
          onRemove={(id) =>
            set(
              ['when', 'detection'],
              rule.detections.filter((item) => item !== id),
            )
          }
        />
        {detectors.isError && <span className="text-xs text-muted">Detector names could not be loaded</span>}
      </div>

      <div className="flex flex-col gap-2">
        <span className={heading}>And the data class is</span>
        <ChipList
          items={rule.dataClasses.map((id) => ({ id, label: classLabel(id) }))}
          empty="Any data class"
          addLabel="Add data class"
          addOptions={addableClasses}
          readOnly={readOnly}
          onAdd={(id) => set(['when', 'data_class'], [...rule.dataClasses, id])}
          onRemove={(id) =>
            set(
              ['when', 'data_class'],
              rule.dataClasses.filter((item) => item !== id),
            )
          }
        />
        <span className="text-xs text-muted">With more than one value in a group, any of them matches. Both groups must match.</span>
      </div>

      <Select
        placeholder="Select a provider"
        label="Sent to provider"
        value={provider.value}
        disabled={readOnly}
        options={provider.options}
        onValueChange={(value) => set(['when', 'provider'], value ? [value] : [])}
        hint={providers.isError ? 'Providers could not be loaded' : undefined}
      />

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Select
          placeholder="Choose an action"
          label="Then"
          value={rule.action}
          disabled={readOnly}
          options={actions}
          hint={hint}
          onValueChange={(value) => onText(setAction(text, index, value as ActionId, rule.target))}
        />
        {rule.action === 'route' && (
          <Select
            placeholder="Select a route"
            label="Local route"
            value={rule.target}
            disabled={readOnly}
            options={routeOptions}
            onValueChange={(value) => onText(setAction(text, index, 'route', value))}
            hint={routes.isError ? 'Routes could not be loaded' : 'The model that receives the request'}
          />
        )}
      </div>

      {scopeNote(rule.action, rule.detections.length > 0) && (
        <p className="m-0 rounded-lg bg-page px-3 py-2 text-xs text-secondary">{scopeNote(rule.action, rule.detections.length > 0)}</p>
      )}

      {rule.action === 'block' && (
        <Field
          placeholder="For example, Remove credentials and try again"
          label="Message to the app"
          hint="Shown to the app when the request is blocked"
          value={rule.message}
          disabled={readOnly}
          onChange={(event) => onText(setField(text, index, ['then', 'message'], event.target.value))}
        />
      )}

      {!readOnly && (
        <div>
          <Button size="sm" onClick={onRemove}>
            Remove policy
          </Button>
        </div>
      )}
    </div>
  )
}
