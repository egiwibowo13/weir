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
    ['Key', 'Key ID', 'Application', 'Requests', 'Tokens in', 'Tokens out', 'Last used'],
    ...keys.map((key) => [
      key.name,
      maskedKey(key),
      key.application,
      key.requests,
      key.tokens_in,
      key.tokens_out,
      key.last_used_at ?? '',
    ]),
  ]
  return rows.map((row) => row.map(cell).join(',')).join('\n') + '\n'
}
