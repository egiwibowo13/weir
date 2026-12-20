import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { Button, Field, Panel } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useUpdateApplication, type Application, type ApplicationPatch } from '../api'
import { count, formErrors, limitError, parseLimit } from '../format'
import { Facts, panelAction } from './Facts'
import { FormError } from './FormParts'

const limitText = (limit: number | null) => (limit === null ? '' : count(limit))

const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 2 })

/** The monthly budgets of the keys of one application, added up. */
export function budgetOf(usage: Schemas['Usage'] | undefined, applicationId: string) {
  let limit = 0
  let spent = 0
  let keys = 0
  for (const key of usage?.keys ?? []) {
    if (key.application_id !== applicationId || !key.budget) continue
    keys += 1
    limit += Number(key.budget.monthly_limit_usd)
    spent += Number(key.budget.spent_usd)
  }
  return keys === 0 ? undefined : { limit, spent }
}

export function LimitsPanel({
  application,
  usage,
  onEdit,
}: {
  application: Application
  usage: Schemas['Usage'] | undefined
  onEdit: () => void
}) {
  const budget = budgetOf(usage, application.id)
  return (
    <Panel
      title="Limits"
      action={
        <button type="button" onClick={onEdit} className={panelAction}>
          Edit
        </button>
      }
    >
      <Facts
        columns={3}
        items={[
          ['Requests', application.rpm_limit === null ? 'No limit' : `${count(application.rpm_limit)} per minute`],
          ['Tokens', application.tpm_limit === null ? 'No limit' : `${count(application.tpm_limit)} per minute`],
          ['Budget', budget ? `${usd.format(budget.limit)} a month` : 'No budget'],
        ]}
      />
    </Panel>
  )
}

/** The Limits tab: both limits in one form. */
export function LimitsForm({ application }: { application: Application }) {
  const update = useUpdateApplication(application.id)
  const [initial, setInitial] = useState(() => ({ rpm: limitText(application.rpm_limit), tpm: limitText(application.tpm_limit) }))
  const [form, setForm] = useState(initial)
  const [local, setLocal] = useState<Record<string, string>>({})
  const [saved, setSaved] = useState(false)
  const server = formErrors(update.error)
  const errors = { ...server.fields, ...local }
  const changed = form.rpm !== initial.rpm || form.tpm !== initial.tpm

  function submit(event: FormEvent) {
    event.preventDefault()
    const rpm = parseLimit(form.rpm)
    const tpm = parseLimit(form.tpm)
    const invalid: Record<string, string> = {}
    if (rpm === undefined) invalid.rpm_limit = limitError
    if (tpm === undefined) invalid.tpm_limit = limitError
    setLocal(invalid)
    if (rpm === undefined || tpm === undefined) return

    const patch: ApplicationPatch = {}
    if (form.rpm !== initial.rpm) patch.rpm_limit = rpm
    if (form.tpm !== initial.tpm) patch.tpm_limit = tpm
    setSaved(false)
    update.mutate(patch, {
      onSuccess: () => {
        setInitial(form)
        setSaved(true)
      },
    })
  }

  return (
    <Panel title="Limits" className="max-w-[760px]">
      <p className="m-0 text-[13px] text-muted">
        Requests over a limit are refused until the minute ends. Keys can set their own lower limit.
      </p>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label="Requests per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.rpm}
            onChange={(e) => setForm({ ...form, rpm: e.target.value })}
            error={errors.rpm_limit}
          />
          <Field
            label="Tokens per minute"
            inputMode="numeric"
            placeholder="No limit"
            value={form.tpm}
            onChange={(e) => setForm({ ...form, tpm: e.target.value })}
            error={errors.tpm_limit}
          />
        </div>
        <p className="m-0 text-xs text-muted">
          Monthly budgets are set per key on the <Link to={paths.usage}>Usage page</Link>.
        </p>
        {server.message && <FormError message={server.message} />}
        <div className="flex items-center justify-end gap-2.5 border-t border-line-soft pt-4">
          {saved && !changed && (
            <span role="status" className="mr-auto text-[13px] text-muted">
              Saved
            </span>
          )}
          <Button disabled={!changed || update.isPending} onClick={() => setForm(initial)}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" disabled={!changed || update.isPending}>
            Save limits
          </Button>
        </div>
      </form>
    </Panel>
  )
}
