import { useState } from 'react'
import { Button, Card, Chip } from '../../../shared/components'
import { useOwnRoute, type ApplicationSetup, type Model } from '../api'
import { formatSeconds, formErrors } from '../format'
import { EditRouteDialog } from './EditRouteDialog'
import { Facts, Hint } from './Facts'
import { FormError } from './FormParts'

export const modelLabel = (model: Model | null) => (model ? `${model.display_name} (${model.provider_model})` : 'None')

export function ModelSection({ setup }: { setup: ApplicationSetup }) {
  const { application, route, primary_model: primary, fallback_model: fallback, route_shared_with: sharedWith } = setup
  const [editing, setEditing] = useState(false)
  const own = useOwnRoute(application.id)

  if (!route) {
    return (
      <Card title="Model">
        <p className="m-0 text-[13px] text-muted">
          This application has no route yet, so requests cannot reach a model. Create a new application to get one set
          up for you.
        </p>
      </Card>
    )
  }

  const shared = sharedWith.length
  return (
    <Card
      title="Model"
      actions={
        <Button size="sm" onClick={() => setEditing(true)}>
          {route.managed_by_file ? 'View route' : 'Edit model settings'}
        </Button>
      }
    >
      <Facts
        items={[
          ['Route', <span key="route" className="font-mono">{route.name}</span>],
          ['Primary model', modelLabel(primary)],
          ['Fallback', modelLabel(fallback)],
          ['Timeout', formatSeconds(route.timeout_ms)],
          ['Retries', String(route.max_retries)],
        ]}
      />
      {route.managed_by_file && (
        <div>
          <Chip tone="blue">Set in weir.yaml</Chip>
        </div>
      )}
      {shared > 0 && (
        <div role="status" className="flex flex-col gap-2 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[13px] text-warning">
          <span className="font-semibold">Shared with {shared} {shared === 1 ? 'app' : 'apps'}</span>
          <span>{sharedWith.join(', ')} also use this route. A change here applies to all of them.</span>
          {!route.managed_by_file && (
            <div>
              <Button size="sm" disabled={own.isPending} onClick={() => own.mutate(undefined)}>
                Use its own route
              </Button>
            </div>
          )}
          {own.isError && <FormError message={formErrors(own.error).message ?? 'The route was not created'} />}
        </div>
      )}
      <Hint>Your app sends the route name as the model in every request.</Hint>
      {editing && (
        <EditRouteDialog route={route} sharedWith={sharedWith} onClose={() => setEditing(false)} />
      )}
    </Card>
  )
}
