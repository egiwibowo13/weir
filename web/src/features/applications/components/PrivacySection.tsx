import { Card, Chip, Select, SegmentedControl, type PrivacyMode } from '../../../shared/components'
import { useUpdateApplication, useUpdateModel, type ApplicationSetup } from '../api'
import { classOptions, formErrors } from '../format'
import { Hint } from './Facts'
import { FormError, modeOptions } from './FormParts'

const modeHelp: Record<PrivacyMode, string> = {
  monitor: 'Detects and logs sensitive data but never changes a request. Use it to try policies on real traffic.',
  balanced:
    'Masks confidential data before it reaches cloud models and keeps restricted data on local models. If detection fails, the request continues and an alert is sent.',
  strict:
    'Confidential data only goes to providers with zero retention. Responses are fully scanned. If detection fails, the request is blocked.',
}

export function PrivacySection({ setup }: { setup: ApplicationSetup }) {
  const { application, primary_model: model } = setup
  const update = useUpdateApplication(application.id)
  const updateModel = useUpdateModel(model?.id ?? '')
  // The choice shows at once, while it is saved.
  const mode = update.isPending ? (update.variables.mode ?? application.mode) : application.mode
  const maxClass = updateModel.isPending ? (updateModel.variables.max_class ?? model?.max_class) : model?.max_class
  const modeError = formErrors(update.error)
  const classError = formErrors(updateModel.error)

  return (
    <Card title="Privacy">
      <div className="flex flex-col gap-3">
        <SegmentedControl
          label="Privacy mode"
          options={modeOptions}
          value={mode}
          onChange={(next) => {
            if (next !== mode && !update.isPending) update.mutate({ mode: next })
          }}
        />
        <p className="m-0 max-w-[460px] text-[13px] leading-[1.55] text-secondary">{modeHelp[mode]}</p>
        {update.isError && <FormError message={modeError.message ?? modeError.fields.mode ?? 'Privacy mode was not saved'} />}
      </div>
      {model && maxClass && (
        <div className="flex flex-col gap-2">
          <Select
            label="Highest data class for the model"
            value={maxClass}
            disabled={model.managed_by_file || updateModel.isPending}
            options={classOptions}
            onChange={(e) => updateModel.mutate({ max_class: e.target.value as typeof model.max_class })}
            hint={`Applies to ${model.display_name} for every route that uses it. Data above this class never goes to it.`}
          />
          {model.managed_by_file && <Chip tone="blue">Set in weir.yaml</Chip>}
          {updateModel.isError && (
            <FormError message={classError.message ?? classError.fields.max_class ?? 'The data class was not saved'} />
          )}
        </div>
      )}
      <Hint>Policies add rules on top of the mode.</Hint>
    </Card>
  )
}
