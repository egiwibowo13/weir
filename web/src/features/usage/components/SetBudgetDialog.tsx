import { useState, type FormEvent } from 'react'
import { Button, Checkbox, ConfirmDialog, Dialog, Field, Select } from '../../../shared/components'
import { useBudgets, useDeleteBudget, useSetBudget, type Budget, type BudgetInput, type KeyUsage } from '../api'
import { budgetShare, formErrors, maskedKey, money, parseAmount } from '../format'

type OnExhaust = NonNullable<BudgetInput['on_exhaust']>

const resetDays = Array.from({ length: 28 }, (_, index) => ({
  value: String(index + 1),
  label: `Day ${index + 1} of each month`,
}))

const alertLevels = [50, 80, 90]

const exhaustOptions: { value: OnExhaust; label: string }[] = [
  { value: 'block', label: 'Block new requests' },
  { value: 'alert', label: 'Alert only' },
  { value: 'local', label: 'Switch to local models' },
]

/** About what the month will cost, from what is spent so far. */
function forecast(spent: number, resetDay: number, now = new Date()): string | undefined {
  const start = new Date(now.getFullYear(), now.getMonth() - (now.getDate() < resetDay ? 1 : 0), resetDay)
  const end = new Date(start.getFullYear(), start.getMonth() + 1, resetDay)
  const elapsed = Math.max((now.getTime() - start.getTime()) / 86_400_000, 1)
  const length = (end.getTime() - start.getTime()) / 86_400_000
  if (spent <= 0) return undefined
  const expected = money(String((spent / elapsed) * length))
  const when =
    resetDay === 1
      ? `by the end of ${start.toLocaleDateString('en-US', { month: 'long' })}`
      : `before the budget resets on day ${resetDay}`
  return `At this pace you will reach about ${expected} ${when}.`
}

export function SetBudgetDialog({ keyUsage, onClose }: { keyUsage: KeyUsage; onClose: () => void }) {
  const budgets = useBudgets()
  const saved = budgets.data?.find((budget) => budget.scope === 'api_key' && budget.scope_id === keyUsage.api_key_id)
  const hasBudget = keyUsage.budget !== null
  // The saved settings arrive after the dialog opens, so the form waits for them.
  const waiting = hasBudget && budgets.isPending

  return (
    <Dialog
      title="Set budget"
      subtitle={`${keyUsage.name} · ${maskedKey(keyUsage)}`}
      width="lg"
      onClose={onClose}
    >
      {waiting ? (
        <p className="m-0 text-[13px] text-muted">Loading the budget…</p>
      ) : (
        <BudgetForm
          // Starts again when the saved settings arrive.
          key={saved?.monthly_limit_usd ?? 'new'}
          keyUsage={keyUsage}
          saved={saved}
          onClose={onClose}
        />
      )}
    </Dialog>
  )
}

function BudgetForm({
  keyUsage,
  saved,
  onClose,
}: {
  keyUsage: KeyUsage
  saved: Budget | undefined
  onClose: () => void
}) {
  const set = useSetBudget(keyUsage.api_key_id)
  const remove = useDeleteBudget(keyUsage.api_key_id)
  const [form, setForm] = useState(() => ({
    limit: saved ? String(Number(saved.monthly_limit_usd)) : '',
    resetDay: String(saved?.reset_day ?? 1),
    alertPct: String(saved?.alert_pct ?? 80),
    onExhaust: (saved?.on_exhaust ?? 'block') as OnExhaust,
    email: saved?.email_alerts ?? false,
  }))
  const [local, setLocal] = useState<Record<string, string>>({})
  const [confirmRemove, setConfirmRemove] = useState(false)
  const change = (next: Partial<typeof form>) => setForm((current) => ({ ...current, ...next }))

  const failure = formErrors(set.error ?? remove.error)
  const errors = { ...failure.fields, ...local }
  const levels = alertLevels.includes(Number(form.alertPct))
    ? alertLevels
    : [...alertLevels, Number(form.alertPct)].sort((a, b) => a - b)

  function submit(event: FormEvent) {
    event.preventDefault()
    const limit = parseAmount(form.limit)
    if (!limit) {
      setLocal({ monthly_limit_usd: 'Enter an amount in USD, such as 3000' })
      return
    }
    setLocal({})
    set.mutate(
      {
        monthly_limit_usd: limit,
        reset_day: Number(form.resetDay),
        alert_pct: Number(form.alertPct),
        on_exhaust: form.onExhaust,
        email_alerts: form.email,
      },
      { onSuccess: onClose },
    )
  }

  const budget = keyUsage.budget
  const spent = budget?.spent_usd
  const share = budget && spent ? budgetShare(spent, budget.monthly_limit_usd) : 0
  const pace = spent ? forecast(Number(spent), Number(form.resetDay)) : undefined

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field
          label="Monthly budget"
          inputMode="decimal"
          placeholder="$3,000"
          value={form.limit}
          onChange={(event) => change({ limit: event.target.value })}
          error={errors.monthly_limit_usd}
        />
        <Select
          placeholder="Select a day"
          label="Resets on"
          value={form.resetDay}
          onValueChange={(value) => change({ resetDay: value })}
          options={resetDays}
          error={errors.reset_day}
        />
        <Select
          placeholder="Select a level"
          label="Alert me at"
          value={form.alertPct}
          onValueChange={(value) => change({ alertPct: value })}
          options={levels.map((level) => ({ value: String(level), label: `${level}% of budget` }))}
          error={errors.alert_pct}
        />
        <Select
          placeholder="Select an action"
          label="When the budget runs out"
          value={form.onExhaust}
          onValueChange={(value) => change({ onExhaust: value as OnExhaust })}
          options={exhaustOptions}
          error={errors.on_exhaust}
        />
      </div>

      {budget && spent !== undefined && (
        <div className="flex flex-col gap-2 rounded-[10px] bg-page px-4 py-3.5 text-[13px]">
          <div className="flex justify-between gap-2">
            <span className="text-muted">Spent this month</span>
            <span className="font-mono">{money(spent)}</span>
          </div>
          <div
            role="progressbar"
            aria-label="Budget spent"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={share}
            className="h-1.5 rounded-[3px] bg-line"
          >
            <div className="h-1.5 rounded-[3px] bg-primary" style={{ width: `${share}%` }} />
          </div>
          {pace && <span className="text-muted">{pace}</span>}
        </div>
      )}

      <label className="flex items-center gap-2.5 text-[13px]">
        <Checkbox checked={form.email} onCheckedChange={(checked) => change({ email: checked === true })} />
        Email admins when the alert triggers
      </label>

      {failure.message && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {failure.message}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        {saved ? (
          <Button className="text-danger" onClick={() => setConfirmRemove(true)}>
            Remove budget
          </Button>
        ) : (
          <span />
        )}
        <div className="flex gap-2.5">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={set.isPending}>
            Save budget
          </Button>
        </div>
      </div>
      {confirmRemove && (
        <ConfirmDialog
          title="Remove this budget?"
          description="The key has no spending limit and no alerts until you set a new budget."
          confirmLabel="Remove budget"
          pending={remove.isPending}
          error={remove.isError ? failure.message : undefined}
          onConfirm={() => remove.mutate(undefined, { onSuccess: onClose })}
          onClose={() => setConfirmRemove(false)}
        />
      )}
    </form>
  )
}
