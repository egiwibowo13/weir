import { useState } from 'react'
import { Button, Card, Chip, EmptyState, ErrorState, Input, Loading, PageHeader, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, type ChipTone } from '../../../shared/components'
import { cn } from '../../../shared/cn'
import { useModels, useProviders, useRoutes, type Model, type Provider, type Route } from '../api'
import { ConnectProviderDialog } from '../components/ConnectProviderDialog'
import { EditProviderDialog } from '../components/EditProviderDialog'
import { ManagedChip } from '../components/FormParts'
import { ModelDialog } from '../components/ModelDialog'
import { trainingOptions, zeroRetentionOptions } from '../components/PostureFields'
import { classLabel, formatDate, providerName } from '../format'

const health: Record<Provider['health'], [string, string]> = {
  healthy: ['Healthy', 'bg-[#12916B]'],
  slow: ['Slow', 'bg-[#C27803]'],
  down: ['Down', 'bg-danger'],
  unknown: ['Not checked yet', 'bg-nav-label'],
}

const retentionTones: Record<Provider['posture']['zero_retention'], ChipTone> = {
  enabled: 'teal',
  local_only: 'blue',
  not_set: 'gray',
  not_available: 'gray',
}

const nameButton = 'border-0 bg-transparent p-0 text-left font-[inherit] text-ink underline-offset-2 hover:underline'

type Open = { dialog: 'connect' } | { dialog: 'model'; id?: string } | { dialog: 'provider'; id: string }

export function ProvidersPage() {
  const providers = useProviders()
  const models = useModels()
  const [open, setOpen] = useState<Open | null>(null)
  const close = () => setOpen(null)

  const provider = open?.dialog === 'provider' ? providers.data?.find((item) => item.id === open.id) : undefined
  const model = open?.dialog === 'model' ? models.data?.find((item) => item.id === open.id) : undefined

  return (
    <>
      <PageHeader
        title="Models"
        subtitle="Where your data can go, and how each provider treats it"
        actions={
          <Button variant="primary" onClick={() => setOpen({ dialog: 'connect' })}>
            Connect provider
          </Button>
        }
      />

      <Card title="Data posture">
        <p className="m-0 -mt-2.5 text-[13px] text-muted">
          Policies use these values. Check them against each provider&apos;s own documents.
        </p>
        {providers.isPending ? (
          <Loading />
        ) : !providers.data ? (
          <ErrorState error={providers.error} onRetry={() => void providers.refetch()} />
        ) : providers.data.length === 0 ? (
          <EmptyState title="No providers yet" description="Connect a provider so apps can reach models." />
        ) : (
          <ProviderTable providers={providers.data} onOpen={(id) => setOpen({ dialog: 'provider', id })} />
        )}
      </Card>

      <ModelsCard
        models={models}
        providers={providers.data ?? []}
        onAdd={() => setOpen({ dialog: 'model' })}
        onOpen={(id) => setOpen({ dialog: 'model', id })}
      />

      {open?.dialog === 'connect' && <ConnectProviderDialog onClose={close} />}
      {provider && <EditProviderDialog key={provider.id} provider={provider} onClose={close} />}
      {open?.dialog === 'model' && (!open.id || model) && (
        <ModelDialog key={model?.id} model={model} providers={providers.data ?? []} onClose={close} />
      )}
    </>
  )
}

function ProviderTable({ providers, onOpen }: { providers: Provider[]; onOpen: (id: string) => void }) {
  return (
    <Table label="Providers" minWidth={820} bordered>
      <TableHeader>
        <TableRow>
          {['Provider', 'Status', 'Location', 'Zero retention', 'Used for training', 'Last verified'].map((heading) => (
            <TableHead key={heading}>
              {heading}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {providers.map((provider) => {
          const [status, dot] = health[provider.health]
          const { posture } = provider
          return (
            <TableRow key={provider.id} onActivate={() => onOpen(provider.id)}>
              <TableHead scope="row">
                <div className="flex flex-col items-start gap-1">
                  <button type="button" className={cn(nameButton, 'font-semibold')} onClick={() => onOpen(provider.id)}>
                    {providerName(provider)}
                  </button>
                  {provider.managed_by_file && <ManagedChip />}
                </div>
              </TableHead>
              <TableCell>
                {provider.enabled ? (
                  <span className="inline-flex items-center gap-1.5">
                    <span aria-hidden="true" className={cn('size-2 rounded-full', dot)} />
                    {status}
                  </span>
                ) : (
                  <span className="text-muted">Turned off</span>
                )}
              </TableCell>
              <TableCell>{posture.location || <span className="text-muted">Not set</span>}</TableCell>
              <TableCell>
                <Chip tone={retentionTones[posture.zero_retention]}>
                  {zeroRetentionOptions.find((option) => option.value === posture.zero_retention)?.label}
                </Chip>
              </TableCell>
              <TableCell>{trainingOptions.find((option) => option.value === posture.training_use)?.label}</TableCell>
              <TableCell>
                {posture.verified_at ? (
                  formatDate(posture.verified_at)
                ) : posture.zero_retention === 'local_only' ? (
                  'Self hosted'
                ) : (
                  <span className="text-warning">Not verified yet</span>
                )}
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

/** Names of the applications whose routes use each model. */
function modelOwners(routes: Route[]) {
  const owners = new Map<string, Set<string>>()
  for (const route of routes) {
    for (const id of [route.primary_model_id, route.fallback_model_id]) {
      if (!id) continue
      const names = owners.get(id) ?? new Set<string>()
      route.used_by.forEach((name) => names.add(name))
      owners.set(id, names)
    }
  }
  return owners
}

function owner(names: Set<string> | undefined) {
  if (!names || names.size === 0) return null
  return names.size === 1 ? [...names][0] : 'Shared'
}

interface ModelsCardProps {
  models: ReturnType<typeof useModels>
  providers: Provider[]
  onAdd: () => void
  onOpen: (id: string) => void
}

function ModelsCard({ models, providers, onAdd, onOpen }: ModelsCardProps) {
  const [search, setSearch] = useState('')
  const routes = useRoutes()
  const byId = new Map(providers.map((provider) => [provider.id, provider]))
  const owners = modelOwners(routes.data ?? [])
  const needle = search.trim().toLowerCase()
  const shown = models.data?.filter(
    (model) => model.display_name.toLowerCase().includes(needle) || model.slug.includes(needle),
  )

  const price = (model: Model) => {
    if (model.price_in_per_mtok !== null) return `$${model.price_in_per_mtok}`
    const provider = byId.get(model.provider_id)
    return provider?.posture.zero_retention === 'local_only' ? 'Self hosted' : 'No price set'
  }

  return (
    <Card
      title="Models"
      actions={
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-[13px] text-muted">
            Search
            <Input
              type="search"
              placeholder="Model name"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="h-9 w-[220px] text-[13px]"
            />
          </label>
          <Button size="sm" onClick={onAdd} disabled={providers.length === 0}>
            Add model
          </Button>
        </div>
      }
    >
      {models.isPending ? (
        <Loading />
      ) : !models.data ? (
        <ErrorState error={models.error} onRetry={() => void models.refetch()} />
      ) : models.data.length === 0 ? (
        <EmptyState
          title="No models yet"
          description={providers.length === 0 ? 'Connect a provider first.' : 'Add a model to use it in a route.'}
        />
      ) : shown!.length === 0 ? (
        <EmptyState title="No models match your search" />
      ) : (
        <Table label="Models" minWidth={820} bordered>
          <TableHeader>
            <TableRow>
              {['Model', 'Provider', 'Owned by', 'Allowed data', 'Latency p95', 'Cost per 1M in', 'Enabled'].map((heading) => (
                <TableHead key={heading}>
                  {heading}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {shown!.map((model) => {
              const provider = byId.get(model.provider_id)
              return (
                <TableRow key={model.id} onActivate={() => onOpen(model.id)}>
                  <TableCell>
                    <div className="flex flex-col items-start gap-1">
                      <button type="button" className={cn(nameButton, 'font-medium')} onClick={() => onOpen(model.id)}>
                        {model.display_name}
                      </button>
                      {model.managed_by_file && <ManagedChip />}
                    </div>
                  </TableCell>
                  <TableCell>{provider ? providerName(provider) : 'Unknown'}</TableCell>
                  <TableCell>{owner(owners.get(model.id))}</TableCell>
                  <TableCell>{classLabel(model.max_class)}</TableCell>
                  <TableCell className="font-mono">
                    {model.latency_p95_ms === null
                      ? 'No data'
                      : model.latency_p95_ms < 1000
                        ? `${model.latency_p95_ms} ms`
                        : `${(model.latency_p95_ms / 1000).toFixed(1)} s`}
                  </TableCell>
                  <TableCell className="font-mono">{price(model)}</TableCell>
                  <TableCell>
                    <span className={cn('font-medium', model.enabled ? 'text-primary' : 'text-muted')}>
                      {model.enabled ? 'Yes' : 'No'}
                    </span>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}
      <p className="m-0 text-xs text-muted">Prices are estimates you set. Weir uses them for cost tracking only.</p>
    </Card>
  )
}
