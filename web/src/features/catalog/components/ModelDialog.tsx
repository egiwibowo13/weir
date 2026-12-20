import { useState, type FormEvent } from 'react'
import { Button, Dialog, Field, Select } from '../../../shared/components'
import { useCreateModel, useDeleteModel, useUpdateModel, type Model, type Provider } from '../api'
import { idOf } from '../../../shared/id'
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
  const [providerId, setProviderId] = useState(model?.provider_id ?? providers[0]?.id ?? '')
  const [providerModel, setProviderModel] = useState(model?.provider_model ?? '')
  const [maxClass, setMaxClass] = useState<Model['max_class']>(model?.max_class ?? 'internal')
  const [priceIn, setPriceIn] = useState(model?.price_in_per_mtok ?? '')
  const [priceOut, setPriceOut] = useState(model?.price_out_per_mtok ?? '')
  const [enabled, setEnabled] = useState(model?.enabled ?? true)

  const readOnly = model?.managed_by_file ?? false
  const server = formErrors(create.error ?? update.error ?? remove.error)

  /**
   * The model ID is Weir's own name for the model. Nobody types it, it is made
   * from the provider and the model name. A taken ID gets a number.
   */
  function createWithId(values: Omit<Parameters<typeof create.mutate>[0], 'slug' | 'provider_id'>, provider: string, attempt: number) {
    const base = idOf(`${provider}-${values.provider_model}`)
    const slug = attempt === 1 ? base : `${base.slice(0, 95)}-${attempt}`
    create.mutate(
      { ...values, slug, provider_id: providerId },
      {
        onSuccess: onClose,
        onError: (error) => {
          if (formErrors(error).fields.slug && attempt < 9) createWithId(values, provider, attempt + 1)
        },
      },
    )
  }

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
      const provider = providers.find((item) => item.id === providerId)
      createWithId(values, provider?.slug ?? 'model', 1)
    }
  }

  return (
    <Dialog title={model ? model.display_name : 'Add model'} width="lg" onClose={onClose}>
      {readOnly && <ManagedNote />}
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-[18px] border-0 p-0">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field
              placeholder="For example, Claude Sonnet"
              label="Display name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              error={server.fields.display_name}
            />
            <Select
              placeholder="Select a provider"
              label="Provider"
              disabled={Boolean(model)}
              value={providerId}
              onValueChange={(value) => setProviderId(value)}
              options={providers.map((provider) => ({ value: provider.id, label: providerName(provider) }))}
              error={server.fields.provider_id}
            />
            <Field
              placeholder="The name your provider uses"
              label="Model name"
              hint="Sent to the provider as is"
              value={providerModel}
              onChange={(e) => setProviderModel(e.target.value)}
              error={server.fields.provider_model}
            />
          </div>
          <Select
            placeholder="Select a data class"
            label="Allowed data"
            value={maxClass}
            onValueChange={(value) => setMaxClass(value as Model['max_class'])}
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
              noun="model"
              consequence="Routes that use this model stop working until you pick another."
              error={remove.isError ? server.message : undefined}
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
