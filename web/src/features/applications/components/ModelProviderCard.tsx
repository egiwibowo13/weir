import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { Button, Chip, Panel, Select } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useOwnProvider, useOwnRoute, useUpdateModel, type ApplicationSetup } from '../api'
import { classOptions, date, formatSeconds, formErrors, kindLabels } from '../format'
import { ChangeModelDialog } from './ChangeModelDialog'
import { EditRouteDialog } from './EditRouteDialog'
import { Facts, Hint, panelAction } from './Facts'
import { FormError } from './FormParts'
import { ProviderKeyDialog } from './ProviderKeyDialog'
import { modelLabel } from './modelParts'
import { PostureChips, healthTone } from './providerParts'

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-3.5">
      <h3 className="m-0 text-xs font-semibold tracking-[0.6px] text-muted uppercase">{title}</h3>
      {children}
    </div>
  )
}

function Shared({ names, what, children }: { names: string[]; what: string; children?: ReactNode }) {
  return (
    <div role="status" className="flex flex-col gap-2 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[13px] text-warning">
      <span className="font-semibold">
        Shared with {names.length} {names.length === 1 ? 'app' : 'apps'}
      </span>
      <span>
        {names.join(', ')} also use this {what}. A change here applies to all of them.
      </span>
      {children}
    </div>
  )
}

/** The model, the provider behind it and the route, as one card on the Model tab. */
export function ModelProviderCard({ setup }: { setup: ApplicationSetup }) {
  const {
    application,
    route,
    primary_model: primary,
    fallback_model: fallback,
    provider,
    route_shared_with: routeShared,
    provider_shared_with: providerShared,
  } = setup
  const [changing, setChanging] = useState(false)
  const [key, setKey] = useState(false)
  const [settings, setSettings] = useState(false)
  const ownRoute = useOwnRoute(application.id)
  const ownProvider = useOwnProvider(application.id)
  const updateModel = useUpdateModel(primary?.id ?? '')
  const maxClass = updateModel.isPending ? (updateModel.variables.max_class ?? primary?.max_class) : primary?.max_class
  const classError = formErrors(updateModel.error)
  const fromFile = route?.managed_by_file ?? false

  if (!route) {
    return (
      <Panel title="Model and provider">
        <p className="m-0 text-[13px] text-muted">
          This application has no model yet, so requests cannot be answered. Create a new application to get one set up
          for you.
        </p>
      </Panel>
    )
  }

  const health = provider ? healthTone[provider.health] : undefined
  return (
    <Panel
      title="Model and provider"
      action={
        <div className="flex flex-wrap gap-2">
          {!fromFile && (
            <Button size="sm" variant="primary" onClick={() => setChanging(true)}>
              Change model
            </Button>
          )}
          {provider && !provider.managed_by_file && (
            <Button size="sm" onClick={() => setKey(true)}>
              Change API key
            </Button>
          )}
        </div>
      }
    >
      <div className="grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] gap-x-10 gap-y-6">
        <Group title="Model">
          <Facts
            items={[
              ['Primary model', primary ? modelLabel(primary) : 'None'],
              ['Fallback', fallback ? modelLabel(fallback) : <span className="text-warning">None set</span>],
              [
                'Timeout and retries',
                <span key="t" className="inline-flex flex-wrap items-center gap-x-3">
                  {formatSeconds(route.timeout_ms)}, {route.max_retries} {route.max_retries === 1 ? 'retry' : 'retries'}
                  <button type="button" aria-label="Edit timeout and retries" onClick={() => setSettings(true)} className={panelAction}>
                    {fromFile ? 'View' : 'Edit'}
                  </button>
                </span>,
              ],
            ]}
          />
          {primary && maxClass && (
            <div className="flex flex-col gap-2">
              <Select
                label="Highest data class this model may receive"
                placeholder="Select a data class"
                value={maxClass}
                disabled={primary.managed_by_file || updateModel.isPending}
                options={classOptions}
                onValueChange={(value) => updateModel.mutate({ max_class: value as typeof primary.max_class })}
                hint={`Applies to ${primary.display_name} wherever it is used. Data above this class never goes to it.`}
              />
              {updateModel.isError && (
                <FormError message={classError.message ?? classError.fields.max_class ?? 'The data class was not saved'} />
              )}
            </div>
          )}
        </Group>

        <Group title="Provider">
          {provider ? (
            <Facts
              items={[
                ['Type', kindLabels[provider.kind]],
                [
                  'Health',
                  health && (
                    <span key="h" className="inline-flex items-center gap-1.5">
                      <span aria-hidden="true" className={`size-2 rounded-full ${health[2]}`} />
                      {health[0]}
                      {provider.health_latency_ms !== null && ` · ${provider.health_latency_ms} ms`}
                    </span>
                  ),
                ],
                ...(provider.base_url
                  ? ([['Address', <span key="a" className="font-mono text-[13px]">{provider.base_url}</span>, true]] as [string, ReactNode, boolean][])
                  : []),
                ['API key', provider.has_credentials ? 'Stored, encrypted' : 'Not stored'],
                [
                  'Verified',
                  provider.posture.verified_at ? (
                    date(provider.posture.verified_at)
                  ) : (
                    <span className="text-warning">Not verified yet</span>
                  ),
                ],
                ['Data posture', <PostureChips key="p" provider={provider} />, true],
              ]}
            />
          ) : (
            <p className="m-0 text-[13px] text-muted">No provider is connected to this application yet.</p>
          )}
        </Group>
      </div>

      {(fromFile || provider?.managed_by_file) && <Chip tone="blue">Set in weir.yaml</Chip>}
      {routeShared.length > 0 && (
        <Shared names={routeShared} what="model setup">
          {!fromFile && (
            <div>
              <Button size="sm" disabled={ownRoute.isPending} onClick={() => ownRoute.mutate(undefined)}>
                Use its own model setup
              </Button>
            </div>
          )}
          {ownRoute.isError && <FormError message={formErrors(ownRoute.error).message ?? 'The model setup was not created'} />}
        </Shared>
      )}
      {provider && providerShared.length > 0 && (
        <Shared names={providerShared} what="provider">
          {!provider.managed_by_file && (
            <div>
              <Button size="sm" disabled={ownProvider.isPending} onClick={() => ownProvider.mutate(undefined)}>
                Use its own key
              </Button>
            </div>
          )}
          {ownProvider.isError && (
            <FormError message={formErrors(ownProvider.error).message ?? 'The provider was not created'} />
          )}
        </Shared>
      )}
      <Hint>
        Your code can use model auto for the default model, or the name of any model below.{' '}
        {provider && providerShared.length === 0 && 'The provider key is only used by this application. '}
        <Link to={paths.providers}>Edit data posture in Models</Link>
      </Hint>

      {changing && <ChangeModelDialog setup={setup} onClose={() => setChanging(false)} />}
      {settings && <EditRouteDialog route={route} sharedWith={routeShared} onClose={() => setSettings(false)} />}
      {key && provider && <ProviderKeyDialog provider={provider} sharedWith={providerShared} onClose={() => setKey(false)} />}
    </Panel>
  )
}
