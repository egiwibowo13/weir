import type { ReactNode } from 'react'
import { cn } from '../cn'
import type { Schemas } from '../api'

export type ChipTone = 'gray' | 'teal' | 'amber' | 'red' | 'blue'

const tones: Record<ChipTone, string> = {
  gray: 'bg-line-soft text-secondary',
  teal: 'bg-primary-soft text-primary',
  amber: 'bg-warning-soft text-warning',
  red: 'bg-danger-soft text-danger',
  blue: 'bg-local-soft text-local',
}

export function Chip({ tone = 'gray', children }: { tone?: ChipTone; children: ReactNode }) {
  return <span className={cn('inline-block rounded-full px-2 py-[3px] text-xs', tones[tone])}>{children}</span>
}

export type DataClass = NonNullable<Schemas['Event']['data_class']>

const dataClasses: Record<DataClass, [string, ChipTone]> = {
  public: ['Public', 'teal'],
  internal: ['Internal', 'gray'],
  confidential: ['Confidential', 'amber'],
  restricted: ['Restricted', 'red'],
}

export function DataClassChip({ value }: { value: DataClass }) {
  const [label, tone] = dataClasses[value]
  return <Chip tone={tone}>{label}</Chip>
}

export type PrivacyMode = Schemas['Application']['mode']

const modes: Record<PrivacyMode, [string, ChipTone]> = {
  monitor: ['Monitor', 'gray'],
  balanced: ['Balanced', 'amber'],
  strict: ['Strict', 'red'],
}

export function ModeChip({ value }: { value: PrivacyMode }) {
  const [label, tone] = modes[value]
  return <Chip tone={tone}>{label}</Chip>
}

export type Decision = NonNullable<Schemas['Event']['decision']>

const decisions: Record<Decision, [string, string]> = {
  allowed: ['Allowed', 'text-secondary'],
  masked: ['Masked', 'text-primary'],
  kept_local: ['Kept local', 'text-local'],
  blocked: ['Blocked', 'text-danger'],
  logged_only: ['Logged only', 'text-secondary'],
  rate_limited: ['Rate limited', 'text-warning'],
  budget_blocked: ['Over budget', 'text-warning'],
  error: ['Error', 'text-danger'],
}

/** The designs show a decision as colored text, not as a filled chip. */
export function DecisionChip({ value }: { value: Decision }) {
  const [label, color] = decisions[value]
  return <span className={cn('font-medium', color)}>{label}</span>
}
