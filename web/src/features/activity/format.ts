import type { ActivityEvent, Detection, EventDetail } from './api'

/** Short name for the table, long name for the details. */
const detectionNames: Record<string, [string, string]> = {
  EMAIL: ['Email', 'Email address'],
  PHONE: ['Phone', 'Phone number'],
  CREDIT_CARD: ['Card number', 'Card number'],
  IBAN: ['IBAN', 'IBAN'],
  IP_ADDRESS: ['IP address', 'IP address'],
  PERSON: ['Name', 'Person name'],
  ADDRESS: ['Address', 'Street address'],
  ID_NIK: ['NIK', 'NIK'],
  ID_NPWP: ['NPWP', 'NPWP'],
  ID_KK: ['KK number', 'KK number'],
  ID_BPJS: ['BPJS number', 'BPJS number'],
  ID_BANK_ACCOUNT: ['Bank account', 'Bank account'],
  ID_PLATE: ['Plate number', 'Vehicle plate number'],
  SECRET_API_KEY: ['API key', 'API key'],
  PRIVATE_KEY: ['Private key', 'Private key'],
  JWT: ['Access token', 'Access token'],
  DB_CONNECTION: ['Database link', 'Database connection string'],
  HEALTH_TERMS: ['Health data', 'Health data'],
}

/** Turns an identifier such as api_key_created into words. */
export function words(id: string) {
  const text = id.replace(/[_.-]+/g, ' ').trim().toLowerCase()
  const acronyms = text.replace(/\b(api|id|url)\b/g, (word) => word.toUpperCase())
  return acronyms.charAt(0).toUpperCase() + acronyms.slice(1)
}

export function detectionName(type: string, form: 'short' | 'long' = 'short') {
  const names = detectionNames[type]
  if (names) return names[form === 'short' ? 0 : 1]
  return words(type.replace(/^CUSTOM_/, ''))
}

export function detectedText(detections: Detection[]) {
  return detections.map(({ type, count }) => `${detectionName(type)} ×${count}`).join(', ')
}

export const dataClassNames = {
  public: 'Public',
  internal: 'Internal',
  confidential: 'Confidential',
  restricted: 'Restricted',
} as const

export const decisionNames = {
  allowed: 'Allowed',
  masked: 'Masked',
  kept_local: 'Kept local',
  blocked: 'Blocked',
  logged_only: 'Logged only',
  rate_limited: 'Rate limited',
  budget_blocked: 'Over budget',
  error: 'Error',
} as const

export const modeNames = { monitor: 'Monitor', balanced: 'Balanced', strict: 'Strict' } as const

const date = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })
const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' })

/** Today shows the time only, other days the date too. */
export function tableTime(ts: string, now = new Date()) {
  const at = new Date(ts)
  if (date.format(at) === date.format(now)) return time.format(at)
  return `${at.getFullYear() === now.getFullYear() ? day.format(at) : date.format(at)}, ${time.format(at)}`
}

export function fullTime(ts: string) {
  const at = new Date(ts)
  return `${date.format(at)}, ${time.format(at)}`
}

export function duration(ms: number | null) {
  if (ms === null) return 'None'
  return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(2)} s`
}

export function shortHash(hash: string, head = 6, tail = 6) {
  return hash.length > head + tail ? `${hash.slice(0, head)}…${hash.slice(-tail)}` : hash
}

export function actionText(event: Pick<ActivityEvent, 'action'>) {
  return event.action ? words(event.action) : 'Change'
}

/** What happened to the request, in one sentence. */
function outcome(event: EventDetail) {
  const model = event.model ?? 'the model'
  const route = event.route_name ? ` through route ${event.route_name}` : ''
  switch (event.decision) {
    case 'allowed':
      return `The request went to ${model}${route} without changes.`
    case 'masked':
      return `Sensitive values were replaced before the request went to ${model}${route}.`
    case 'kept_local':
      return `The request went to ${event.model ?? 'a model'}${route} on your own server.`
    case 'logged_only':
      return `Monitor mode records what it finds and sends the request unchanged to ${model}${route}.`
    case 'blocked':
      return 'The request did not reach a model.'
    case 'rate_limited':
      return 'The request was over the rate limit.'
    case 'budget_blocked':
      return 'The request was over the budget.'
    case 'error':
      return 'The request ended with an error.'
    default:
      return null
  }
}

export interface Reason {
  text: string
  /** A rule name, shown in the code font between text and after. */
  code?: string
  after?: string
}

/** Why Weir decided as it did, from what the event records. */
export function reasons(event: EventDetail): Reason[] {
  const list: Reason[] = []
  if (event.data_class) {
    const found = event.detections.map(({ type }) => detectionName(type, 'long'))
    const what = found.length
      ? `Weir found ${new Intl.ListFormat('en-GB').format(found)}.`
      : 'Weir found nothing sensitive.'
    list.push({ text: `${what} The request was classified as ${dataClassNames[event.data_class]}.` })
  }
  const version = event.policy_version === null ? '' : `, policy set default, version ${event.policy_version}`
  if (event.matched_rules.length > 0) {
    list.push({
      text: event.matched_rules.length === 1 ? 'Rule ' : 'Rules ',
      code: event.matched_rules.join(', '),
      after: ` matched${version}.`,
    })
  } else if (version) {
    list.push({ text: `No rule matched${version}.` })
  }
  const result = outcome(event)
  if (result) list.push({ text: result })
  if (event.error_code) list.push({ text: 'Error code ', code: event.error_code, after: '.' })
  if (event.warnings.length > 0) list.push({ text: 'Warnings: ', code: event.warnings.join(', '), after: '.' })
  return list
}
