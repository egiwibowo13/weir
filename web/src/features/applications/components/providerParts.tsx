import { Chip, type ChipTone } from '../../../shared/components'
import type { Provider } from '../api'
import { retentionLabels, trainingLabels } from '../format'

export const healthTone: Record<Provider['health'], [string, ChipTone, string]> = {
  unknown: ['Not checked', 'gray', 'bg-nav-label'],
  healthy: ['Healthy', 'teal', 'bg-[#12916B]'],
  slow: ['Slow', 'amber', 'bg-warning'],
  down: ['Down', 'red', 'bg-danger'],
}

export const zeroRetentionTone = (zero: Provider['posture']['zero_retention']): ChipTone =>
  zero === 'enabled' || zero === 'local_only' ? 'teal' : 'amber'

export function PostureChips({ provider }: { provider: Provider }) {
  const { posture } = provider
  return (
    <span className="flex flex-wrap gap-1.5">
      <Chip tone={zeroRetentionTone(posture.zero_retention)}>{retentionLabels[posture.zero_retention]}</Chip>
      <Chip tone={posture.training_use === 'no' ? 'teal' : posture.training_use === 'yes' ? 'red' : 'gray'}>
        {trainingLabels[posture.training_use]}
      </Chip>
      {posture.location && <Chip>{posture.location}</Chip>}
      {!posture.verified_at && <Chip>Not verified</Chip>}
    </span>
  )
}
