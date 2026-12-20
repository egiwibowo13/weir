import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { Button, Card, Chip, type ChipTone } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { ApplicationSetup, Provider } from '../api'
import { date, kindLabels, providerName, retentionLabels, trainingLabels } from '../format'
import { Facts, Hint } from './Facts'
import { ProviderKeyDialog } from './ProviderKeyDialog'

const healthTone: Record<Provider['health'], [string, ChipTone]> = {
  unknown: ['Not checked', 'gray'],
  healthy: ['Healthy', 'teal'],
  slow: ['Slow', 'amber'],
  down: ['Down', 'red'],
}

export function ProviderSection({ setup }: { setup: ApplicationSetup }) {
  const { provider, application } = setup
  const [changing, setChanging] = useState(false)

  if (!provider) {
    return (
      <Card title="Provider">
        <p className="m-0 text-[13px] text-muted">No provider is connected to this application yet.</p>
      </Card>
    )
  }

  const [healthLabel, tone] = healthTone[provider.health]
  const posture = provider.posture
  return (
    <Card
      title="Provider"
      actions={
        !provider.managed_by_file && (
          <Button size="sm" onClick={() => setChanging(true)}>
            Change API key
          </Button>
        )
      }
    >
      <Facts
        items={[
          ['Name', providerName(provider)],
          ['Type', kindLabels[provider.kind]],
          ...(provider.base_url ? ([['Address', <span key="a" className="font-mono">{provider.base_url}</span>]] as [string, ReactNode][]) : []),
          ['Status', <Chip key="s" tone={tone}>{healthLabel}</Chip>],
          ['API key', provider.has_credentials ? 'Stored' : 'Not stored'],
          [
            'Data posture',
            <span key="p" className="flex flex-wrap gap-1.5">
              <Chip tone={posture.zero_retention === 'enabled' || posture.zero_retention === 'local_only' ? 'teal' : 'gray'}>
                {retentionLabels[posture.zero_retention]}
              </Chip>
              <Chip tone={posture.training_use === 'no' ? 'teal' : posture.training_use === 'yes' ? 'red' : 'gray'}>
                {trainingLabels[posture.training_use]}
              </Chip>
              {posture.location && <Chip>{posture.location}</Chip>}
            </span>,
          ],
          ['Verified', posture.verified_at ? date(posture.verified_at) : 'Not verified yet'],
        ]}
      />
      {provider.managed_by_file && (
        <div>
          <Chip tone="blue">Set in weir.yaml</Chip>
        </div>
      )}
      <Hint>
        The provider is shared. Edit its data posture on <Link to={paths.providers}>Providers and Models</Link>.
      </Hint>
      {changing && <ProviderKeyDialog provider={provider} application={application} onClose={() => setChanging(false)} />}
    </Card>
  )
}
