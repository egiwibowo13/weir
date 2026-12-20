import { MoreHorizontal, Plus } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { Button, ErrorState, Loading, ConfirmDialog } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '../../../shared/ui/breadcrumb'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '../../../shared/ui/dropdown-menu'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../../shared/ui/tabs'
import { useApplicationSetup, useDeleteApplication, useKeys, useUsage } from '../api'
import { ActivityTab } from '../components/ActivityTab'
import { CreateKeyDialog } from '../components/CreateKeyDialog'
import { LimitsForm } from '../components/LimitsPanel'
import { ApplicationModelsPanel } from '../components/ApplicationModelsPanel'
import { ModelProviderCard } from '../components/ModelProviderCard'
import { OverviewTab } from '../components/OverviewTab'
import { KeysTab } from '../components/KeysTab'
import { PrivacyTab } from '../components/PrivacyTab'
import { healthTone } from '../components/providerParts'
import { SettingsTab } from '../components/SettingsTab'
import { date, formErrors, kindLabels } from '../format'
import { cn } from '../../../shared/cn'
import { modeInfo } from '../../../shared/components'

const tabs = ['overview', 'keys', 'privacy', 'model', 'limits', 'activity', 'settings'] as const
type Tab = (typeof tabs)[number]
const labels: Record<Tab, string> = {
  overview: 'Overview',
  keys: 'Keys',
  privacy: 'Privacy',
  model: 'Model',
  limits: 'Limits',
  activity: 'Activity',
  settings: 'Settings',
}

const initials = (name: string) =>
  name
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part.charAt(0).toUpperCase())
    .join('') || '?'

export function ApplicationPage({ applicationId }: { applicationId: string }) {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const setup = useApplicationSetup(applicationId)
  const usage = useUsage()
  const keys = useKeys(applicationId)
  const [creating, setCreating] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const remove = useDeleteApplication(applicationId)

  const requested = params.get('tab')
  const tab: Tab = tabs.find((item) => item === requested) ?? 'overview'
  const go = (next: Tab) => setParams(next === 'overview' ? {} : { tab: next }, { replace: false })
  const name = setup.data?.application.name
  const leave = () => void navigate(paths.applications, { replace: true })

  return (
    <Tabs value={tab} onValueChange={(next) => go(next as Tab)} className="gap-6">
      {/* The header spans the width of the page, edge to edge. */}
      <div className="-mx-4 -mt-4 flex flex-col gap-4 border-b border-line bg-surface px-4 pt-5 sm:-mx-9 sm:px-9 md:-mt-7">
        <Breadcrumb>
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbLink asChild>
                <Link to={paths.applications}>All applications</Link>
              </BreadcrumbLink>
            </BreadcrumbItem>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbPage>{name ?? 'Application'}</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>

        {setup.data && (
          <Header
            setup={setup.data}
            onEdit={() => go('settings')}
            onCreateKey={() => setCreating(true)}
            onDelete={() => setDeleting(true)}
          />
        )}

        <TabsList variant="line" aria-label="Application sections" className="h-auto w-full justify-start gap-1 overflow-x-auto rounded-none bg-transparent p-0">
          {tabs.map((item) => (
            <TabsTrigger
              key={item}
              value={item}
              className="h-auto flex-none rounded-none px-3 pt-2.5 pb-3 text-sm after:!bottom-0 after:!bg-primary data-[state=active]:font-semibold data-[state=active]:text-ink"
            >
              {labels[item]}
              {item === 'keys' && keys.data && (
                <span className="rounded-full bg-line-soft px-[7px] py-px text-[11px] font-normal text-secondary">
                  {keys.data.filter((key) => !key.revoked_at).length}
                </span>
              )}
            </TabsTrigger>
          ))}
        </TabsList>
      </div>

      {setup.isPending ? (
        <Loading />
      ) : !setup.data ? (
        <ErrorState error={setup.error} onRetry={() => void setup.refetch()} />
      ) : (
        <div key={applicationId} className="max-w-[1200px]">
          <TabsContent value="overview">
            <OverviewTab setup={setup.data} usage={usage.data} go={go} />
          </TabsContent>
          <TabsContent value="keys">
            <KeysTab application={setup.data.application} usage={usage.data} />
          </TabsContent>
          <TabsContent value="privacy">
            <PrivacyTab application={setup.data.application} />
          </TabsContent>
          <TabsContent value="model">
            <div className="flex flex-col gap-5">
              <ModelProviderCard setup={setup.data} />
              <ApplicationModelsPanel setup={setup.data} />
            </div>
          </TabsContent>
          <TabsContent value="limits">
            <LimitsForm application={setup.data.application} />
          </TabsContent>
          <TabsContent value="activity">
            <ActivityTab applicationId={applicationId} />
          </TabsContent>
          <TabsContent value="settings">
            <SettingsTab application={setup.data.application} onDeleted={leave} />
          </TabsContent>
        </div>
      )}

      {creating && setup.data && <CreateKeyDialog application={setup.data.application} onClose={() => setCreating(false)} />}
      {deleting && setup.data && (
        <ConfirmDialog
          title={`Delete ${setup.data.application.name}?`}
          description="Its keys are revoked right away and requests that use this application stop working. Audit history is kept. This cannot be undone."
          confirmLabel="Delete application"
          pending={remove.isPending}
          error={remove.isError ? formErrors(remove.error).message : undefined}
          onConfirm={() => remove.mutate(undefined, { onSuccess: leave })}
          onClose={() => {
            remove.reset()
            setDeleting(false)
          }}
        />
      )}
    </Tabs>
  )
}

function Header({
  setup,
  onEdit,
  onCreateKey,
  onDelete,
}: {
  setup: NonNullable<ReturnType<typeof useApplicationSetup>['data']>
  onEdit: () => void
  onCreateKey: () => void
  onDelete: () => void
}) {
  const { application, provider } = setup
  const mode = modeInfo[application.mode]
  const ModeIcon = mode.icon
  const health = provider ? healthTone[provider.health] : undefined
  return (
    <div className="flex flex-wrap items-start justify-between gap-4">
      <div className="flex min-w-0 items-center gap-4">
        <span
          aria-hidden="true"
          className="inline-flex size-12 flex-none items-center justify-center rounded-xl bg-primary-soft text-[17px] font-semibold text-primary"
        >
          {initials(application.name)}
        </span>
        <div className="flex min-w-0 flex-col gap-1.5">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="m-0 text-2xl font-semibold tracking-[-0.2px]">{application.name}</h1>
            <span
              className={cn(
                'inline-flex items-center gap-1.5 rounded-full px-2.5 py-[3px] text-xs font-medium',
                application.mode === 'strict' ? 'bg-ink text-white' : 'bg-segment text-secondary',
              )}
            >
              <ModeIcon className="size-3" aria-hidden />
              {mode.name}
            </span>
            {health && provider && (
              <span className="inline-flex items-center gap-1.5 text-xs text-secondary">
                <span aria-hidden="true" className={cn('size-2 rounded-full', health[2])} />
                {health[0]}
              </span>
            )}
          </div>
          <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-[13px] text-muted">
            {provider && <span>{kindLabels[provider.kind]} provider</span>}
            <span>Created {date(application.created_at)}</span>
          </div>
        </div>
      </div>
      <div className="flex items-center gap-2">
        <Button onClick={onEdit}>Edit</Button>
        <Button variant="primary" onClick={onCreateKey}>
          <Plus className="size-3.5" aria-hidden />
          Create key
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button aria-label="More actions" className="w-10 px-0">
              <MoreHorizontal className="size-4" aria-hidden />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem variant="destructive" onSelect={onDelete}>
              Delete application
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  )
}
