import type { Schemas } from '../../shared/api'

/** Singular and plural names of common detection types. */
const typeNames: Record<string, [string, string]> = {
  EMAIL: ['email address', 'email addresses'],
  PHONE: ['phone number', 'phone numbers'],
  CREDIT_CARD: ['card number', 'card numbers'],
  IBAN: ['IBAN', 'IBANs'],
  IP_ADDRESS: ['IP address', 'IP addresses'],
}

/** All other types are counted together. */
const otherNames: [string, string] = ['sensitive value', 'sensitive values']

function found(detections: Schemas['Detection'][]) {
  if (detections.length === 0) return 'Weir found no sensitive data.'
  const counts = new Map<[string, string], number>()
  for (const { type, count } of detections) {
    const names = typeNames[type] ?? otherNames
    counts.set(names, (counts.get(names) ?? 0) + count)
  }
  const parts = Array.from(counts, ([[one, many], count]) => `${count} ${count === 1 ? one : many}`)
  return `Weir found ${new Intl.ListFormat('en').format(parts)}.`
}

function outcome(event: Schemas['Event'], mode: Schemas['Application']['mode']) {
  switch (event.decision) {
    case 'masked':
      return 'It was masked before it reached the model.'
    case 'kept_local':
      return 'It stayed on a local model.'
    case 'blocked':
      return 'Weir blocked the request.'
    case 'rate_limited':
      return 'The request was over the rate limit.'
    case 'budget_blocked':
      return 'The request was over the budget.'
    case 'error':
      return 'The request ended with an error.'
    default:
      return mode === 'monitor' && event.detections.length > 0 ? 'In Monitor mode it is logged, not changed.' : ''
  }
}

export function receivedText(event: Schemas['Event'], mode: Schemas['Application']['mode']) {
  return ['First request received.', found(event.detections), outcome(event, mode)].filter(Boolean).join(' ')
}
