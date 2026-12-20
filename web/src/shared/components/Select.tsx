import { cn } from '../cn'
import { Select as SelectRoot, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select'
import { FieldShell, type FieldShellProps } from './Field'

export interface SelectOption {
  value: string
  label: string
  /** A second line under the label, such as an address. */
  description?: string
}

// The select primitive reserves the empty string for "no value".
const EMPTY = '__empty__'
const toItem = (value: string) => (value === '' ? EMPTY : value)

export interface SelectControlProps {
  id?: string
  value: string
  onValueChange: (value: string) => void
  options: SelectOption[]
  disabled?: boolean
  name?: string
  /** Shown when no option matches the value. */
  placeholder: string
  className?: string
  'aria-label'?: string
  'aria-invalid'?: true
  'aria-describedby'?: string
}

/** A shadcn select without a label, for toolbars and table cells. Name it with `aria-label` or a label's `htmlFor`. */
export function SelectControl({
  value,
  onValueChange,
  options,
  disabled,
  name,
  placeholder,
  className,
  id,
  ...aria
}: SelectControlProps) {
  return (
    <SelectRoot
      value={toItem(value)}
      onValueChange={(next) => onValueChange(next === EMPTY ? '' : next)}
      disabled={disabled}
      name={name}
    >
      <SelectTrigger id={id} className={cn('h-10 w-full rounded-lg bg-surface text-sm', className)} {...aria}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent position="popper">
        {options.map((option) => (
          <SelectItem key={option.value} value={toItem(option.value)} description={option.description}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </SelectRoot>
  )
}

type SelectProps = FieldShellProps &
  Omit<SelectControlProps, 'id' | 'className' | 'aria-label' | 'aria-invalid' | 'aria-describedby'>

/** A labelled shadcn select. */
export function Select({ label, hint, error, size, className, ...select }: SelectProps) {
  return (
    <FieldShell label={label} hint={hint} error={error} size={size} className={className}>
      {({ className: sizeClass, ...control }) => <SelectControl {...select} {...control} className={sizeClass} />}
    </FieldShell>
  )
}
