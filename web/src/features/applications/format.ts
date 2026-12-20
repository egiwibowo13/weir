import { ApiError, type Schemas } from '../../shared/api'
import type { ApiKey } from './api'

const day = 24 * 60 * 60 * 1000
/** A key that ends this soon is pointed out. */
const expiresSoonDays = 14

export const count = (value: number) => value.toLocaleString('en-US')

export const requestCount = (value: number) => `${count(value)} ${value === 1 ? 'request' : 'requests'}`

export const date =(iso: string) =>
  new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })

export const maskedKey = (key: Pick<ApiKey, 'kind' | 'last4'>) => `wr_${key.kind}_••••${key.last4}`

export const rateLimit = (rpm: number | null) => (rpm === null ? 'No limit' : `${count(rpm)} per minute`)

function lastUsed(iso: string | null, now: number) {
  if (!iso) return 'never used'
  const minutes = Math.floor((now - Date.parse(iso)) / 60_000)
  if (minutes < 1) return 'used just now'
  if (minutes < 60) return `used ${minutes} min ago`
  if (minutes < 24 * 60) return `used ${Math.floor(minutes / 60)} h ago`
  const days = Math.floor(minutes / (24 * 60))
  return days === 1 ? 'used 1 day ago' : `used ${days} days ago`
}

/** The line beside a key. `requests` is unknown while usage cannot be loaded. */
export function keyStatus(key: ApiKey, requests: number | undefined, now = Date.now()) {
  const left = key.expires_at ? Date.parse(key.expires_at) - now : null
  const expired = left !== null && left <= 0
  const soon = left !== null && left <= expiresSoonDays * day
  let state = lastUsed(key.last_used_at, now)
  if (expired) state = 'expired'
  else if (soon) {
    const days = Math.ceil(left / day)
    state = days === 1 ? 'expires in 1 day' : `expires in ${days} days`
  }
  const text = requests === undefined ? state : `${requestCount(requests)} in 24 h · ${state}`
  return { text: text.charAt(0).toUpperCase() + text.slice(1), warning: soon }
}

export interface AppUsage {
  requests: number
  /**
   * Share of requests that were masked, kept local or blocked, in percent. Rate
   * limited requests are left out. Null when nothing is left to count.
   */
  protected: number | null
}

export function usageOfApp(usage: Schemas['Usage'], applicationId: string): AppUsage {
  let requests = 0
  let limited = 0
  let covered = 0
  for (const key of usage.keys) {
    if (key.application_id !== applicationId) continue
    requests += key.requests
    limited += key.rate_limited
    covered += key.masked + key.kept_local + key.blocked
  }
  const checked = requests - limited
  return { requests, protected: checked > 0 ? Math.round((covered / checked) * 100) : null }
}

export const maxLimit = 1_000_000_000

/**
 * A rate limit as typed, such as "400,000" or "300 per minute". Null means no
 * limit, undefined means the text is not a limit.
 */
export function parseLimit(text: string): number | null | undefined {
  const digits = text
    .trim()
    .replace(/\s*per minute$/i, '')
    .replaceAll(',', '')
  if (digits === '') return null
  if (!/^\d+$/.test(digits)) return undefined
  const value = Number(digits)
  return value >= 1 && value <= maxLimit ? value : undefined
}

export const limitError = 'Enter a whole number above zero, or leave it empty'

export const formatTags = (tags: Record<string, string>) =>
  Object.entries(tags)
    .map(([name, value]) => `${name}: ${value}`)
    .join(', ')

/** Reads "team: support, cost_center: CS01". Undefined means the text is not valid. */
export function parseTags(text: string): Record<string, string> | undefined {
  const tags: [string, string][] = []
  for (const part of text.split(',')) {
    if (part.trim() === '') continue
    const colon = part.indexOf(':')
    const name = part.slice(0, colon).trim()
    if (colon < 0 || name === '') return undefined
    tags.push([name, part.slice(colon + 1).trim()])
  }
  return Object.fromEntries(tags)
}

/** Splits a failed save into messages per field and one for the whole form. */
export function formErrors(error: unknown): { fields: Record<string, string>; message?: string } {
  if (!error) return { fields: {} }
  if (!(error instanceof ApiError)) return { fields: {}, message: 'Weir could not be reached. Check your connection' }
  if (error.code === 'name_taken') return { fields: { name: error.message } }
  if (Object.keys(error.fields).length > 0) return { fields: error.fields }
  return { fields: {}, message: error.message }
}

/** Reads a timeout such as "30 s" as milliseconds, or undefined. */
export function parseTimeout(value: string): number | undefined {
  const match = /^(\d+(?:\.\d{1,3})?)\s*s?$/i.exec(value.trim())
  if (!match) return undefined
  const ms = Math.round(Number(match[1]) * 1000)
  return ms >= 1 && ms <= 3_600_000 ? ms : undefined
}

export function parseRetries(value: string): number | undefined {
  const text = value.trim()
  return /^\d+$/.test(text) && Number(text) <= 10 ? Number(text) : undefined
}

export const timeoutError = 'Enter seconds, up to 3600'
export const retriesError = 'Enter a number from 0 to 10'
export const formatSeconds = (ms: number) => `${ms / 1000} s`

export const classOptions: { value: Schemas['Model']['max_class']; label: string }[] = [
  { value: 'public', label: 'Up to Public' },
  { value: 'internal', label: 'Up to Internal' },
  { value: 'confidential', label: 'Up to Confidential' },
  { value: 'restricted', label: 'All, including Restricted' },
]

export const kindLabels: Record<Schemas['Provider']['kind'], string> = {
  openai: 'OpenAI',
  anthropic: 'Anthropic',
  ollama: 'Ollama',
  openai_compatible: 'OpenAI compatible',
}

export const providerName = (provider: Pick<Schemas['Provider'], 'slug' | 'kind'>) =>
  provider.slug === provider.kind ? kindLabels[provider.kind] : provider.slug

export const retentionLabels: Record<Schemas['Posture']['zero_retention'], string> = {
  not_set: 'Retention not set',
  enabled: 'Zero retention',
  not_available: 'No zero retention',
  local_only: 'Local only',
}

export const trainingLabels: Record<Schemas['Posture']['training_use'], string> = {
  yes: 'Trains on data',
  no: 'No training',
  unknown: 'Training unknown',
}

export const others = (n: number) => `${n} other ${n === 1 ? 'app' : 'apps'}`

/** The gateway listens on its own port, next to the dashboard. */
export const gatewayUrl = () => `${window.location.protocol}//${window.location.hostname}:8080/v1`
