import { useState } from 'react'
import type { Schemas } from '../../../shared/api'
import { Button, Card } from '../../../shared/components'
import type { ApplicationSetup } from '../api'
import { date, formatTags } from '../format'
import { EditApplicationDialog } from './EditApplicationDialog'
import { Facts } from './Facts'
import { KeysSection } from './KeysSection'
import { LimitsSection } from './LimitsSection'
import { ModelSection } from './ModelSection'
import { PrivacySection } from './PrivacySection'
import { ProviderSection } from './ProviderSection'
import { QuickStart } from './QuickStart'

interface ApplicationDetailProps {
  setup: ApplicationSetup
  usage: Schemas['Usage'] | undefined
  onDeleted: () => void
}

export function ApplicationDetail({ setup, usage, onDeleted }: ApplicationDetailProps) {
  const application = setup.application
  const [editing, setEditing] = useState(false)
  const tags = formatTags(application.tags)

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
      <Card
        title="Overview"
        actions={
          <Button size="sm" onClick={() => setEditing(true)}>
            Edit settings
          </Button>
        }
      >
        <Facts
          items={[
            ['Name', application.name],
            ['Tags', tags ? <span key="t" className="font-mono">{tags}</span> : 'None'],
            ['Created', date(application.created_at)],
          ]}
        />
      </Card>
      <PrivacySection setup={setup} />
      <ModelSection setup={setup} />
      <ProviderSection setup={setup} />
      <KeysSection application={application} usage={usage} />
      <LimitsSection application={application} />
      <div className="lg:col-span-2">
        <QuickStart setup={setup} />
      </div>

      {editing && (
        <EditApplicationDialog
          application={application}
          onClose={() => setEditing(false)}
          onDeleted={() => {
            setEditing(false)
            onDeleted()
          }}
        />
      )}
    </div>
  )
}
