import { useState } from 'react'
import { Button, Card, Chip, EmptyState, ErrorState, Loading, PageHeader, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import { useModels, useProviders, useRoutes, type Route } from '../api'
import { ManagedChip } from '../components/FormParts'
import { RouteDetail } from '../components/RouteDetail'
import { RouteDialog } from '../components/RouteDialog'

export function RoutesPage() {
  const routes = useRoutes()
  const models = useModels()
  // Only tells whether a route stays local. The page works without it.
  const providers = useProviders()
  const [selectedId, setSelectedId] = useState<string>()
  const [dialog, setDialog] = useState<'new' | 'edit' | null>(null)

  const list = routes.data
  const selected = list?.find((route) => route.id === selectedId) ?? list?.[0]
  const model = (id: string | null) => models.data?.find((item) => item.id === id)
  const isLocal = (route: Route) => {
    const providerId = model(route.primary_model_id)?.provider_id
    return providers.data?.find((item) => item.id === providerId)?.posture.zero_retention === 'local_only'
  }
  const pending = routes.isPending || models.isPending
  const failed = !routes.data ? routes : !models.data ? models : null

  return (
    <>
      <PageHeader
        title="Routes"
        subtitle="Apps call a stable name. You decide which model answers."
        actions={
          <Button variant="primary" onClick={() => setDialog('new')} disabled={!models.data}>
            New route
          </Button>
        }
      />

      {pending ? (
        <Loading />
      ) : failed ? (
        <ErrorState error={failed.error} onRetry={() => void failed.refetch()} />
      ) : list!.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No routes yet" description="Create a route so apps can call a model by a stable name." />
        </div>
      ) : (
        <>
          <Card padding="none" aria-label="All routes">
            <Table label="Routes" minWidth={820}>
              <TableHeader>
                <TableRow>
                  {['Route name', 'Primary model', 'Fallback', 'Used by', 'Requests (24h)'].map((heading) => (
                    <TableHead key={heading}>
                      {heading}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {list!.map((route) => (
                  <TableRow key={route.id} selected={route.id === selected?.id} onActivate={() => setSelectedId(route.id)}>
                    <TableHead scope="row">
                      <div className="flex flex-wrap items-center gap-2">
                        <button
                          type="button"
                          aria-pressed={route.id === selected?.id}
                          onClick={() => setSelectedId(route.id)}
                          className="border-0 bg-transparent p-0 text-left font-mono font-medium text-ink underline-offset-2 hover:underline"
                        >
                          {route.name}
                        </button>
                        {!route.enabled && <Chip>Turned off</Chip>}
                        {route.managed_by_file && <ManagedChip />}
                      </div>
                    </TableHead>
                    <TableCell>{model(route.primary_model_id)?.display_name ?? 'Unknown'}</TableCell>
                    <TableCell>
                      {model(route.fallback_model_id)?.display_name ?? (
                        <span className="text-muted">{isLocal(route) ? 'None, local only' : 'None'}</span>
                      )}
                    </TableCell>
                    <TableCell>{route.used_by.join(', ') || <span className="text-muted">None</span>}</TableCell>
                    <TableCell className="font-mono">{route.requests_24h.toLocaleString('en-US')}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Card>
          {selected && (
            <RouteDetail
              // Starts over when the route changes, here or in the dialog.
              key={`${selected.id} ${selected.timeout_ms} ${selected.max_retries}`}
              route={selected}
              primary={model(selected.primary_model_id)}
              fallback={model(selected.fallback_model_id)}
              onEdit={() => setDialog('edit')}
            />
          )}
        </>
      )}

      {dialog === 'new' && models.data && (
        <RouteDialog models={models.data} onClose={() => setDialog(null)} onSaved={(route) => setSelectedId(route.id)} />
      )}
      {dialog === 'edit' && selected && models.data && (
        <RouteDialog key={selected.id} route={selected} models={models.data} onClose={() => setDialog(null)} />
      )}
    </>
  )
}
