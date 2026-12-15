import { useId, type ComponentProps, type ReactNode } from 'react'
import { cn } from '../cn'

export interface ControlProps {
  id: string
  className: string
  'aria-invalid': true | undefined
  'aria-describedby': string | undefined
}

export interface FieldShellProps {
  label: ReactNode
  hint?: ReactNode
  error?: string
  /** `lg` is the 44px control of the sign in page. */
  size?: 'md' | 'lg'
  className?: string
}

const controlClass =
  'box-border w-full rounded-lg border border-input bg-surface px-3 font-[inherit] text-sm font-normal text-ink disabled:bg-page disabled:text-muted aria-invalid:border-danger'

/** Label, hint and error around any control, such as a textarea. */
export function FieldShell({
  label,
  hint,
  error,
  size = 'md',
  className,
  children,
}: FieldShellProps & { children: (control: ControlProps) => ReactNode }) {
  const id = useId()
  const hintId = hint ? `${id}-hint` : undefined
  const errorId = error ? `${id}-error` : undefined
  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      <label htmlFor={id} className="text-[13px] font-medium">
        {label}
      </label>
      {children({
        id,
        className: cn(controlClass, size === 'lg' ? 'min-h-11' : 'min-h-10'),
        'aria-invalid': error ? true : undefined,
        'aria-describedby': [hintId, errorId].filter(Boolean).join(' ') || undefined,
      })}
      {hint && (
        <span id={hintId} className="text-xs text-muted">
          {hint}
        </span>
      )}
      {error && (
        <span id={errorId} className="text-xs text-danger">
          {error}
        </span>
      )}
    </div>
  )
}

type FieldProps = FieldShellProps & Omit<ComponentProps<'input'>, 'size' | 'className'>

/** A labelled input. */
export function Field({ label, hint, error, size, className, ...input }: FieldProps) {
  return (
    <FieldShell label={label} hint={hint} error={error} size={size} className={className}>
      {(control) => <input type="text" {...input} {...control} />}
    </FieldShell>
  )
}
