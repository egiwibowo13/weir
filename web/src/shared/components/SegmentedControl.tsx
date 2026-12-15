import { cn } from '../cn'

interface SegmentedControlProps<T extends string> {
  /** Names the group for screen readers. */
  label: string
  options: readonly { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
  size?: 'sm' | 'md'
}

export function SegmentedControl<T extends string>({
  label,
  options,
  value,
  onChange,
  size = 'md',
}: SegmentedControlProps<T>) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5 self-start rounded-[10px] bg-segment p-1">
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          onClick={() => onChange(option.value)}
          className={cn(
            'rounded-lg border-0 text-[13px]',
            size === 'sm' ? 'h-8 px-3.5' : 'h-9 px-4',
            option.value === value ? 'bg-surface font-semibold text-ink' : 'bg-transparent text-muted',
          )}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}
