import { Eye, Lock, ShieldHalf } from 'lucide-react'
import { useId, type ComponentType } from 'react'
import { cn } from '../cn'
import { RadioGroup, RadioGroupItem } from '../ui/radio-group'
import type { PrivacyMode } from './Chip'

interface ModeInfo {
  name: string
  tagline: string
  icon: ComponentType<{ className?: string; 'aria-hidden'?: boolean }>
}

/** What each privacy mode does, in plain words. */
export const modeInfo: Record<PrivacyMode, ModeInfo> = {
  monitor: { name: 'Monitor', tagline: 'Logs only. Changes nothing.', icon: Eye },
  balanced: { name: 'Balanced', tagline: 'Masks confidential data. Restricted stays local.', icon: ShieldHalf },
  strict: { name: 'Strict', tagline: 'Zero retention only. Blocks if detection fails.', icon: Lock },
}

/** What a mode does to each kind of data. Shown on the application page and before a switch. */
export const modeEffects: Record<PrivacyMode, { confidential: string; restricted: string; failure: string }> = {
  monitor: { confidential: 'Logged, not changed', restricted: 'Logged, not changed', failure: 'Request continues' },
  balanced: {
    confidential: 'Masked before it leaves',
    restricted: 'Kept local, or blocked if no local model',
    failure: 'Request continues, admins get an alert',
  },
  strict: {
    confidential: 'Only to zero retention providers',
    restricted: 'Kept local, or blocked if no local model',
    failure: 'Request is blocked',
  },
}

const order: PrivacyMode[] = ['monitor', 'balanced', 'strict']

interface ModeCardsProps {
  /** Names the group for screen readers. */
  label: string
  value: PrivacyMode
  onChange: (mode: PrivacyMode) => void
  disabled?: boolean
  error?: string
}

/** Pick a privacy mode from cards that explain what each one does. */
export function ModeCards({ label, value, onChange, disabled, error }: ModeCardsProps) {
  const base = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-[13px] font-medium">{label}</span>
      <RadioGroup
        aria-label={label}
        value={value}
        onValueChange={(next) => onChange(next as PrivacyMode)}
        disabled={disabled}
        className="grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-3"
      >
        {order.map((mode) => {
          const info = modeInfo[mode]
          const Icon = info.icon
          const id = `${base}-${mode}`
          const selected = value === mode
          return (
            <label
              key={mode}
              htmlFor={id}
              className={cn(
                'relative flex min-w-0 cursor-pointer flex-col gap-2 rounded-xl p-3.5 transition-colors has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-primary',
                selected ? 'border-2 border-primary bg-primary-tint' : 'border border-line bg-surface hover:bg-head',
                disabled && 'cursor-default opacity-60',
              )}
            >
              <RadioGroupItem
                id={id}
                value={mode}
                aria-labelledby={`${id}-name`}
                aria-describedby={`${id}-about`}
                className="absolute top-3.5 right-3.5 border-input bg-surface"
              />
              <span className="flex items-center gap-2 pr-6">
                <span
                  aria-hidden="true"
                  className={cn(
                    'inline-flex size-7 flex-none items-center justify-center rounded-md',
                    selected ? 'bg-primary text-white' : 'bg-segment text-secondary',
                  )}
                >
                  <Icon className="size-4" aria-hidden />
                </span>
                <span id={`${id}-name`} className="text-sm font-semibold">
                  {info.name}
                </span>
              </span>
              <span id={`${id}-about`} className="text-xs leading-normal text-muted">
                {info.tagline}
              </span>
            </label>
          )
        })}
      </RadioGroup>
      {error && <span className="text-xs text-danger">{error}</span>}
    </div>
  )
}
