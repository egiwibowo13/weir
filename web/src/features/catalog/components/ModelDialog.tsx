import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field, Select } from '../../../shared/components'
import { useCreateModel, useDeleteModel, useUpdateModel, type Model, type Provider } from '../api'
import { classOptions, formErrors, providerName } from '../format'
import { DeleteButton, EnabledField, Footer, FormError, ManagedNote } from './FormParts'

interface ModelDialogProps {
  /** Left out to add a model. */
  model?: Model
  providers: Provider[]
  onClose: () => void
}

export function ModelDialog({ model, providers, onClose }: ModelDialogProps) {
  const create = useCreateModel()
  const update = useUpdateModel(model?.id ?? '')
  const remove = useDeleteModel(model?.id ?? '')
  const [displayName, setDisplayName] = useState(model?.display_name ?? '')
  const [slug, setSlug] = useState(model?.slug ?? '')
  const [providerId, setProviderId] = useState(model?.provider_id ?? providers[0]?.id ?? '')
  const [providerModel, setProviderModel] = useState(model?.provider_model ?? '')
  const [maxClass, setMaxClass] = useState<Model['max_class']>(model?.max_class ?? 'internal')
  const [priceIn, setPriceIn] = useState(model?.price_in_per_mtok ?? '')
  const [priceOut, setPriceOut] = useState(model?.price_out_per_mtok ?? '')
  const [enabled, setEnabled] = useState(model?.enabled ?? true)

  const readOnly = model?.managed_by_file ?? false
  const server = formErrors(create.error ?? update.error ?? remove.error)

  function submit(event: FormEvent) {
    event.preventDefault()
    if (readOnly) return
    const values = {
      display_name: displayName.trim(),
      provider_model: providerModel.trim(),
      max_class: maxClass,
      price_in_per_mtok: priceIn.trim() || null,
      price_out_per_mtok: priceOut.trim() || null,
    }
    if (model) {
      remove.reset()
      update.mutate({ ...values, enabled }, { onSuccess: onClose })
    } else {
      create.mutate({ ...values, slug: slug.trim(), provider_id: providerId }, { onSuccess: onClose })
    }
  }

  return (
    <Dialog title={model ? model.display_name : 'Add model'} width="lg" onClose={onClose}>
      {readOnly && <ManagedNote />}
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-[18px] border-0 p-0">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              label="Display name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              error={server.fields.display_name}
            />
            <Field
              label="Model ID"
              className="font-mono"
              disabled={Boolean(model)}
              hint={model ? undefined : 'Lowercase letters, numbers and underscores'}
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
              error={server.fields.slug}
            />
            <Select
              label="Provider"
              disabled={Boolean(model)}
              value={providerId}
              onChange={(e) => setProviderId(e.target.value)}
              options={providers.map((provider) => ({ value: provider.id, label: providerName(provider) }))}
              error={server.fields.provider_id}
            />
            <Field
              label="Model name"
              hint="As the provider calls it"
              value={providerModel}
              onChange={(e) => setProviderModel(e.target.value)}
              error={server.fields.provider_model}
            />
          </div>
          <Select
            label="Allowed data"
            value={maxClass}
            onChange={(e) => setMaxClass(e.target.value as Model['max_class'])}
            options={classOptions}
            error={server.fields.max_class}
          />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              label="Cost per 1M in"
              inputMode="decimal"
              placeholder="No price"
              value={priceIn}
              onChange={(e) => setPriceIn(e.target.value)}
              error={server.fields.price_in_per_mtok}
            />
            <Field
              label="Cost per 1M out"
              inputMode="decimal"
              placeholder="No price"
              value={priceOut}
              onChange={(e) => setPriceOut(e.target.value)}
              error={server.fields.price_out_per_mtok}
            />
          </div>
          {model && <EnabledField checked={enabled} onChange={setEnabled} />}
        </fieldset>
        {server.message && <FormError message={server.message} />}
        <Footer>
          {model && !readOnly && (
            <DeleteButton
              pending={remove.isPending}
              onDelete={() => {
                update.reset()
                remove.mutate(undefined, { onSuccess: onClose })
              }}
            />
          )}
          {readOnly ? (
            <Button onClick={onClose}>Close window</Button>
          ) : (
            <>
              <Button onClick={onClose}>Cancel</Button>
              <Button type="submit" variant="primary" disabled={create.isPending || update.isPending}>
                {model ? 'Save changes' : 'Add model'}
              </Button>
            </>
          )}
        </Footer>
      </form>
    </Dialog>
  )
}
