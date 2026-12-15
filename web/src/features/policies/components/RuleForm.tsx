import { Field, Select, type SelectOption } from '../../../shared/components'
import { useDetectors, useRoutes } from '../api'
import { actionOptions, appliesTo, setAction, setField, type ActionId, type Rule } from '../rules'

interface RuleFormProps {
  rule: Rule
  index: number
  text: string
  onText: (text: string) => void
  readOnly: boolean
}

const heading = 'text-xs font-semibold uppercase tracking-[0.8px] text-muted'

/** The Visual editor of one rule. Every change is written into the YAML text. */
export function RuleForm({ rule, index, text, onText, readOnly }: RuleFormProps) {
  const detectors = useDetectors()
  const routes = useRoutes()

  const nameOf = (id: string) => detectors.data?.find((detector) => detector.detector_id === id)?.name ?? id
  const addable: SelectOption[] = [
    { value: '', label: 'Add detector' },
    ...(detectors.data ?? [])
      .filter((detector) => !rule.detections.includes(detector.detector_id))
      .map((detector) => ({ value: detector.detector_id, label: detector.name })),
  ]
  const routeOptions: SelectOption[] = [{ value: '', label: 'Choose a route' }]
  for (const route of routes.data ?? []) routeOptions.push({ value: route.name, label: route.name })
  if (rule.target && !routeOptions.some((option) => option.value === rule.target)) {
    routeOptions.push({ value: rule.target, label: rule.target })
  }
  // An action outside the list stays visible, so that it is not lost when saving.
  const actions = actionOptions.some((option) => option.value === rule.action)
    ? actionOptions
    : [...actionOptions, { value: rule.action as ActionId, label: rule.action || 'No action' }]

  return (
    <div className="flex flex-col gap-3.5">
      <div className="flex flex-col gap-2">
        <span className={heading}>When the request contains</span>
        <div className="flex flex-wrap items-center gap-2">
          {rule.detections.length === 0 && <span className="text-[13px] text-muted">Any request</span>}
          {rule.detections.map((id) => (
            <span key={id} className="inline-flex items-center gap-1.5 rounded-lg bg-segment py-1 pr-1 pl-2.5 text-[13px]">
              {nameOf(id)}
              {!readOnly && (
                <button
                  type="button"
                  aria-label={`Remove ${nameOf(id)}`}
                  onClick={() =>
                    onText(
                      setField(
                        text,
                        index,
                        ['when', 'detection'],
                        rule.detections.filter((item) => item !== id),
                      ),
                    )
                  }
                  className="inline-flex h-6 w-6 items-center justify-center rounded-md border-0 bg-transparent p-0 text-secondary hover:bg-line"
                >
                  <svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                    <path d="M3 3l10 10M13 3L3 13" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
                  </svg>
                </button>
              )}
            </span>
          ))}
          {!readOnly && addable.length > 1 && (
            <select
              aria-label="Add detector"
              value=""
              onChange={(event) =>
                event.target.value &&
                onText(setField(text, index, ['when', 'detection'], [...rule.detections, event.target.value]))
              }
              className="h-8 rounded-lg border border-dashed border-input bg-surface px-2.5 text-[13px] text-primary"
            >
              {addable.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          )}
        </div>
        {detectors.isError && <span className="text-xs text-muted">Detector names could not be loaded</span>}
      </div>

      <div className="flex flex-col gap-2">
        <span className={heading}>Applies to</span>
        <span className="text-sm">{appliesTo(rule)}</span>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Select
          label="Then"
          value={rule.action}
          disabled={readOnly}
          options={actions}
          onChange={(event) => onText(setAction(text, index, event.target.value as ActionId, rule.target))}
        />
        {rule.action === 'route' && (
          <Select
            label="Local route"
            value={rule.target}
            disabled={readOnly}
            options={routeOptions}
            onChange={(event) => onText(setAction(text, index, 'route', event.target.value))}
            hint={routes.isError ? 'Routes could not be loaded' : undefined}
          />
        )}
      </div>

      <Field
        label="Message to the app"
        value={rule.message}
        disabled={readOnly}
        onChange={(event) => onText(setField(text, index, ['then', 'message'], event.target.value))}
      />
    </div>
  )
}
