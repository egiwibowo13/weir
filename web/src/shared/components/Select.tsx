import type { ComponentProps } from 'react'
import { FieldShell, type FieldShellProps } from './Field'

export interface SelectOption {
  value: string
  label: string
}

type SelectProps = FieldShellProps &
  Omit<ComponentProps<'select'>, 'size' | 'className' | 'children'> & { options: SelectOption[] }

/** A labelled native select. */
export function Select({ label, hint, error, size, className, options, ...select }: SelectProps) {
  return (
    <FieldShell label={label} hint={hint} error={error} size={size} className={className}>
      {(control) => (
        <select {...select} {...control}>
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      )}
    </FieldShell>
  )
}
