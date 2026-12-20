import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { Dialog, Field, Select, type PrivacyMode } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useConnectApplication, useProviders, type Application } from '../api'
import { formErrors } from '../format'
import { NewKey } from './CreateKeyDialog'
import { FormFooter, modeOptions } from './FormParts'

interface NewApplicationDialogProps {
  onClose: () => void
  /** Called when the key has been seen and the dialog is done. */
  onCreated: (application: Application) => void
}

export function NewApplicationDialog({ onClose, onCreated }: NewApplicationDialogProps) {
  const providers = useProviders()
  const create = useConnectApplication()
  const [name, setName] = useState('')
  const [providerId, setProviderId] = useState('')
  const [model, setModel] = useState('')
  const [mode, setMode] = useState<PrivacyMode>('balanced')
  const [local, setLocal] = useState<Record<string, string>>({})

  const server = formErrors(create.error)
  const errors = { ...server.fields, ...local }
  const created = create.data
  const list = providers.data ?? []
  // The first provider is chosen until the user picks another.
  const selected = providerId || list[0]?.id || ''

  function submit(event: FormEvent) {
    event.preventDefault()
    const invalid: Record<string, string> = {}
    if (!name.trim()) invalid.application_name = 'Enter a name'
    if (!selected) invalid.provider_id = 'Choose a provider'
    if (!model.trim()) invalid.model = 'Enter a model name'
    setLocal(invalid)
    if (Object.keys(invalid).length > 0) return
    create.mutate({ application_name: name.trim(), provider_id: selected, model: model.trim(), mode })
  }

  return (
    <Dialog
      title={created ? 'Your new key' : 'New application'}
      subtitle={created ? `${created.key.name} · ${created.application.name}` : undefined}
      width="lg"
      onClose={onClose}
      // The answer holds the only copy of the key, so it must not get lost.
      dismiss={create.isPending ? 'none' : created ? 'button' : 'any'}
    >
      {created ? (
        <div className="flex flex-col gap-[18px]">
          <p role="status" className="m-0 text-[13px] text-secondary">
            {created.provider_reused
              ? `Weir created the route ${created.route.name} on the provider ${created.provider.slug}. Its saved credentials were kept.`
              : `Weir created the route ${created.route.name} on the provider ${created.provider.slug}.`}
          </p>
          <NewKey created={created.key} onDone={() => onCreated(created.application)} />
        </div>
      ) : (
        <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
          <Field
            label="Name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            error={errors.application_name ?? errors.name}
          />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Select
              label="Provider"
              value={selected}
              onChange={(e) => setProviderId(e.target.value)}
              options={list.map((provider) => ({ value: provider.id, label: provider.slug }))}
              error={errors.provider_id}
              hint={providers.isError ? 'Providers could not be loaded' : providers.isPending ? 'Loading providers…' : undefined}
            />
            <Field
              label="Model name"
              hint="As the provider names it"
              value={model}
              onChange={(e) => setModel(e.target.value)}
              error={errors.model}
            />
          </div>
          <Select
            label="Privacy mode"
            value={mode}
            onChange={(e) => setMode(e.target.value as PrivacyMode)}
            options={modeOptions}
            error={errors.mode}
          />
          {providers.isSuccess && list.length === 0 && (
            <p className="m-0 text-[13px] text-secondary">
              No provider yet. <Link to={paths.providers}>Add a provider</Link> first, or use Finish setup.
            </p>
          )}
          <span className="text-xs text-muted">
            Weir adds a route named after the application and a first key. You can change both on the application page.
          </span>
          <FormFooter
            submitLabel="Create application"
            pending={create.isPending}
            disabled={providers.isPending}
            onCancel={onClose}
            message={server.message}
          />
        </form>
      )}
    </Dialog>
  )
}
