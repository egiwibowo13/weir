import { ApiError } from '../../shared/api'
import type { KeyUsage } from './api'

export const count = (value: number) => value.toLocaleString('en-US')

/** 1.21M, 842M, 12,400. */
export function compact(value: number): string {
  if (value >= 1_000_000_000) return `${trim(value / 1_000_000_000)}B`
  if (value >= 1_000_000) return `${trim(value / 1_000_000)}M`
  return count(value)
}

const trim = (value: number) => (value >= 100 ? Math.round(value) : Number(value.toFixed(2))).toString()

export const maskedKey = (key: Pick<KeyUsage, 'prefix' | 'last4'>) => `${key.prefix}••••${key.last4}`

export function lastUsed(iso: string | null, now = Date.now()): string {
  if (!iso) return 'Never'
  const minutes = Math.floor((now - Date.parse(iso)) / 60_000)
  if (minutes < 1) return 'Just now'
  if (minutes < 60) return `${minutes} min ago`
  if (minutes < 24 * 60) return `${Math.floor(minutes / 60)} h ago`
  const days = Math.floor(minutes / (24 * 60))
  return days === 1 ? 'Yesterday' : `${days} days ago`
}

/** $2,140, $12.40 or $0.0003, from a decimal string. */
export function money(value: string): string {
  const amount = Number(value)
  const digits = amount >= 100 ? 0 : amount >= 1 ? 2 : amount === 0 ? 0 : 4
  return amount.toLocaleString('en-US', {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: digits === 4 ? 2 : digits,
    maximumFractionDigits: digits,
  })
}

/** What a cost column shows: the amount, or that the model has no price. */
export const costText = (cost: string | null) => (cost === null ? 'No price set' : money(cost))

/** Share of the budget that is spent, from 0 to 100. */
export function budgetShare(spent: string, limit: string): number {
  const total = Number(limit)
  return total > 0 ? Math.min(100, Math.round((Number(spent) / total) * 100)) : 0
}

/** Reads what a person typed as an amount: "$3,000" or "12.50". Undefined when it is not one. */
export function parseAmount(text: string): string | undefined {
  const plain = text.replace(/[$,\s]/g, '')
  return /^\d+(\.\d{1,6})?$/.test(plain) && Number(plain) > 0 ? plain : undefined
}

/** Splits a failed save into messages per field and one for the whole form. */
export function formErrors(error: unknown): { fields: Record<string, string>; message?: string } {
  if (!error) return { fields: {} }
  if (!(error instanceof ApiError)) return { fields: {}, message: 'Weir could not be reached. Check your connection' }
  if (Object.keys(error.fields).length > 0) return { fields: error.fields }
  return { fields: {}, message: error.message }
}

export const shortDay = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })

/** A cell that a spreadsheet would read as a formula is made plain text. */
function cell(value: string | number): string {
  const text = String(value)
  const safe = /^[=+\-@\t\r]/.test(text) ? `'${text}` : text
  return /[",\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe
}

export function keysToCsv(keys: KeyUsage[]): string {
  const rows = [
    ['Key', 'Key ID', 'Application', 'Requests', 'Tokens in', 'Tokens out', 'Cost USD', 'Budget USD', 'Last used'],
    ...keys.map((key) => [
      key.name,
      maskedKey(key),
      key.application,
      key.requests,
      key.tokens_in,
      key.tokens_out,
      key.cost_usd ?? '',
      key.budget?.monthly_limit_usd ?? '',
      key.last_used_at ?? '',
    ]),
  ]
  return rows.map((row) => row.map(cell).join(',')).join('\n') + '\n'
}
