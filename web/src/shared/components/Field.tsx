import { useId, type ComponentProps, type ReactNode } from 'react'
import { cn } from '../cn'
import { Input as InputControl } from '../ui/input'
import { Label } from '../ui/label'
import { Textarea as TextareaControl } from '../ui/textarea'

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

/** Label, hint and error around any control. Spread `control` on an Input, Textarea or SelectControl. */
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
      <Label htmlFor={id} className="text-[13px] font-medium">
        {label}
      </Label>
      {children({
        id,
        className: size === 'lg' ? 'h-11' : '',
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

/** The shadcn input and textarea, with Weir sizing. */
export const Input = InputControl
export const Textarea = TextareaControl

type FieldProps = FieldShellProps & Omit<ComponentProps<'input'>, 'size' | 'className' | 'placeholder'> & {
  /** Every field shows an example or a hint of what to type. */
  placeholder: string
}

/** A labelled input. */
export function Field({ label, hint, error, size, className, ...input }: FieldProps) {
  return (
    <FieldShell label={label} hint={hint} error={error} size={size} className={className}>
      {(control) => <InputControl type="text" {...input} {...control} />}
    </FieldShell>
  )
}
