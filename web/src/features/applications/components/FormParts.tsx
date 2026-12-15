import { Button, Select } from '../../../shared/components'
import type { PrivacyMode } from '../../../shared/components'
import { useRoutes } from '../api'

export const modeOptions: { value: PrivacyMode; label: string }[] = [
  { value: 'monitor', label: 'Monitor' },
  { value: 'balanced', label: 'Balanced' },
  { value: 'strict', label: 'Strict' },
]

interface RouteSelectProps {
  /** Route ID, or empty for none. */
  value: string
  onChange: (value: string) => void
  error?: string
}

export function RouteSelect({ value, onChange, error }: RouteSelectProps) {
  const routes = useRoutes()
  const options = [
    { value: '', label: 'No default route' },
    ...(routes.data ?? []).map((route) => ({ value: route.id, label: route.name })),
  ]
  // Keeps the saved route selected while the list is missing.
  if (value && !options.some((option) => option.value === value)) {
    options.push({ value, label: 'Current route' })
  }
  return (
    <Select
      label="Default route"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      options={options}
      error={error}
      hint={routes.isError ? 'Routes could not be loaded' : routes.isPending ? 'Loading routes…' : undefined}
    />
  )
}

interface FormFooterProps {
  submitLabel: string
  pending: boolean
  onCancel: () => void
  /** A failure that belongs to no single field. */
  message?: string
  variant?: 'primary' | 'danger'
  disabled?: boolean
  cancelDisabled?: boolean
}

export function FormFooter({
  submitLabel,
  pending,
  onCancel,
  message,
  variant = 'primary',
  disabled,
  cancelDisabled,
}: FormFooterProps) {
  return (
    <>
      {message && <FormError message={message} />}
      <div className="flex justify-end gap-2.5">
        <Button onClick={onCancel} disabled={cancelDisabled}>
          Cancel
        </Button>
        <Button type="submit" variant={variant} disabled={pending || disabled}>
          {submitLabel}
        </Button>
      </div>
    </>
  )
}

export function FormError({ message }: { message: string }) {
  return (
    <p role="alert" className="m-0 text-[13px] text-danger">
      {message}
    </p>
  )
}
