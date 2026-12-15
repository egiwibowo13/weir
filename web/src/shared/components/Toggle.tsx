import { cn } from '../cn'

interface ToggleProps {
  /** Read by screen readers. Show the same text beside the switch. */
  label: string
  checked: boolean
  onChange: (checked: boolean) => void
  disabled?: boolean
}

export function Toggle({ label, checked, onChange, disabled }: ToggleProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        'flex h-7 w-12 flex-none rounded-full border-0 p-[3px] disabled:opacity-60',
        checked ? 'justify-end bg-primary' : 'justify-start bg-nav-text',
      )}
    >
      <span className="size-[22px] rounded-full bg-surface" />
    </button>
  )
}
