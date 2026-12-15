import type { ReactNode } from 'react'
import { cn } from '../cn'

interface StatTileProps {
  label: string
  value: ReactNode
  hint?: ReactNode
  tone?: 'ink' | 'primary' | 'local' | 'danger' | 'empty'
}

const tones = {
  ink: 'text-ink',
  primary: 'text-primary',
  local: 'text-local',
  danger: 'text-danger',
  // Darker than the design's #8B98AA, which is below 3:1 on white.
  empty: 'text-muted',
}

export function StatTile({ label, value, hint, tone = 'ink' }: StatTileProps) {
  return (
    <div className="flex flex-col gap-1.5 rounded-xl border border-line bg-surface p-4.5">
      <span className="text-[13px] text-muted">{label}</span>
      <span className={cn('text-[28px] font-semibold', tones[tone])}>{value}</span>
      {hint && <span className="text-xs text-muted">{hint}</span>}
    </div>
  )
}
