import { Field, Select } from '../../../shared/components'
import type { Provider } from '../api'

export interface PostureValues {
  location: string
  zero_retention: Provider['posture']['zero_retention']
  training_use: Provider['posture']['training_use']
  source_url: string
}

export const emptyPosture: PostureValues = {
  location: '',
  zero_retention: 'not_set',
  training_use: 'unknown',
  source_url: '',
}

export const zeroRetentionOptions: { value: PostureValues['zero_retention']; label: string }[] = [
  { value: 'not_set', label: 'Not set' },
  { value: 'enabled', label: 'Enabled' },
  { value: 'not_available', label: 'Not available' },
  { value: 'local_only', label: 'Local only' },
]

export const trainingOptions: { value: PostureValues['training_use']; label: string }[] = [
  { value: 'no', label: 'No' },
  { value: 'yes', label: 'Yes' },
  { value: 'unknown', label: 'Unknown' },
]

/** The request body form of the values. */
export const postureBody = (values: PostureValues) => ({ ...values, source_url: values.source_url.trim() || null })

interface PostureFieldsProps {
  values: PostureValues
  onChange: (values: PostureValues) => void
  errors: Record<string, string>
  local: boolean
}

export function PostureFields({ values, onChange, errors, local }: PostureFieldsProps) {
  const set = (change: Partial<PostureValues>) => onChange({ ...values, ...change })
  return (
    <fieldset className="m-0 flex flex-col gap-3 rounded-xl border border-line p-4">
      <legend className="px-1.5 text-[13px] font-semibold">Data posture</legend>
      <span className="text-xs leading-normal text-muted">
        Fill this from the provider&apos;s own documents. Policies rely on it.
      </span>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field
          label="Location"
          placeholder="Cloud, US"
          value={values.location}
          onChange={(e) => set({ location: e.target.value })}
          error={errors.location}
        />
        <Select
          placeholder="Select an option"
          label="Zero retention"
          value={values.zero_retention}
          onValueChange={(value) => set({ zero_retention: value as PostureValues['zero_retention'] })}
          options={zeroRetentionOptions}
          hint={local ? 'Choose Local only when this server is yours' : undefined}
          error={errors.zero_retention}
        />
        <Select
          placeholder="Select an option"
          label="Used for training"
          value={values.training_use}
          onValueChange={(value) => set({ training_use: value as PostureValues['training_use'] })}
          options={trainingOptions}
          error={errors.training_use}
        />
        <Field
          label="Source link"
          type="url"
          placeholder="Link to the policy page"
          value={values.source_url}
          onChange={(e) => set({ source_url: e.target.value })}
          error={errors.source_url}
        />
      </div>
    </fieldset>
  )
}
