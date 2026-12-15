import type { Overview, Range } from './api'

export const ranges: Record<Range, { option: string; period: string; previous: string }> = {
  '24h': { option: 'Last 24 hours', period: 'the last 24 hours', previous: 'yesterday' },
  '7d': { option: 'Last 7 days', period: 'the last 7 days', previous: 'the previous 7 days' },
  '30d': { option: 'Last 30 days', period: 'the last 30 days', previous: 'the previous 30 days' },
}

export const count = (value: number) => value.toLocaleString('en-US')

export function change({ value, previous }: Overview['requests'], range: Range) {
  const before = ranges[range].previous
  if (previous === 0) return `No requests in ${range === '24h' ? 'the previous 24 hours' : before}`
  const percent = Math.round((Math.abs(value - previous) / previous) * 100)
  if (percent === 0) return `Same as ${before}`
  return `${count(percent)}% ${value > previous ? 'more' : 'fewer'} than ${before}`
}

/**
 * Masked, kept local or blocked requests as a share of all requests that were
 * not rate limited, which is what the traffic buckets add up to.
 */
export function protectedShare({ protected: guarded, traffic }: Overview) {
  const total = traffic.reduce((sum, b) => sum + b.allowed + b.masked + b.kept_local + b.blocked, 0)
  if (total === 0) return null
  return `${Math.round((guarded.value / total) * 1000) / 10}%`
}

const detectionNames: Record<string, string> = {
  EMAIL: 'Email address',
  PHONE: 'Phone number',
  CREDIT_CARD: 'Credit card',
  IBAN: 'IBAN',
  IP_ADDRESS: 'IP address',
  URL_WITH_TOKEN: 'URL with token',
  ID_NIK: 'NIK (Indonesia ID)',
  ID_NPWP: 'NPWP (tax ID)',
  ID_KK: 'Family card number',
  ID_BPJS: 'BPJS number',
  ID_BANK_ACCOUNT: 'Bank account',
  ID_PLATE: 'Vehicle plate',
  SECRET_API_KEY: 'API key or secret',
  PRIVATE_KEY: 'Private key',
  JWT: 'JSON web token',
  DB_CONNECTION: 'Database connection',
  HEALTH_TERMS: 'Health terms',
  PERSON: 'Person name',
  ORG: 'Organization name',
  ADDRESS: 'Address',
}

/** Custom detectors are named after their ID: CUSTOM_MEMBER_NUMBER is "Member number". */
export function detectionName(type: string) {
  const known = detectionNames[type]
  if (known) return known
  const words = type.replace(/^CUSTOM_/, '').split(/[_-]+/).join(' ').toLowerCase()
  return words.charAt(0).toUpperCase() + words.slice(1)
}

const providerNames: Record<string, string> = {
  anthropic: 'Anthropic',
  openai: 'OpenAI',
  ollama: 'Ollama (local)',
}

export const providerName = (slug: string) => providerNames[slug] ?? slug

export const clockTime = (date: Date) =>
  date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })

export const shortDate = (date: Date) => date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })

/** Only the time for today, with the day before it for anything older. */
export function eventTime(ts: string, now = new Date()) {
  const date = new Date(ts)
  const time = date.toLocaleTimeString('en-GB')
  return date.toDateString() === now.toDateString() ? time : `${shortDate(date)}, ${time}`
}
