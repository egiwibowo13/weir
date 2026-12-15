import { parseDocument, isSeq, type Document } from 'yaml'

export type ActionId = 'block' | 'route' | 'tokenize' | 'mask' | 'allow'

export const actionOptions: { value: ActionId; label: string }[] = [
  { value: 'block', label: 'Block the request' },
  { value: 'route', label: 'Keep it on a local model' },
  { value: 'tokenize', label: 'Mask, reversible' },
  { value: 'mask', label: 'Mask, permanent' },
  { value: 'allow', label: 'Allow and log' },
]

/** Short label and text color of an action, for the rule list. */
export const actionBadge: Record<string, { label: string; className: string }> = {
  block: { label: 'Block', className: 'text-danger' },
  route: { label: 'Keep local', className: 'text-local' },
  tokenize: { label: 'Mask, reversible', className: 'text-primary' },
  mask: { label: 'Mask, permanent', className: 'text-primary' },
  allow: { label: 'Allow', className: 'text-muted' },
}

export const emptyPolicyText = 'policy_set: default\npolicies: []\n'

export interface Rule {
  name: string
  detections: string[]
  dataClasses: string[]
  providers: string[]
  providerKinds: string[]
  applications: string[]
  action: string
  target: string
  message: string
}

export interface ParsedRules {
  rules: Rule[]
  /** Set when the text is not YAML or does not have the shape of a policy file. */
  error?: { line: number | null; message: string }
}

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []

const text = (value: unknown): string => (typeof value === 'string' ? value : '')

const record = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' && !Array.isArray(value) ? (value as Record<string, unknown>) : {}

export function parseRules(source: string): ParsedRules {
  const doc = parseDocument(source)
  const first = doc.errors[0]
  if (first) return { rules: [], error: { line: first.linePos?.[0]?.line ?? null, message: first.message.split('\n')[0] ?? first.message } }
  const root = record(doc.toJS())
  const list = root.policies
  if (list === undefined || list === null) return { rules: [] }
  if (!Array.isArray(list)) return { rules: [], error: { line: null, message: 'policies must be a list' } }
  const rules = list.map((item) => {
    const entry = record(item)
    const when = record(entry.when)
    const then = record(entry.then)
    return {
      name: text(entry.name),
      detections: strings(when.detection),
      dataClasses: strings(when.data_class),
      providers: strings(when.provider),
      providerKinds: strings(when.provider_kind),
      applications: strings(when.application),
      action: text(then.action),
      target: text(then.target),
      message: text(then.message),
    }
  })
  return { rules }
}

/** One line for "Applies to", from the other conditions of a rule. */
export function appliesTo(rule: Rule): string {
  const parts: string[] = []
  if (rule.dataClasses.length > 0) parts.push(`Data class ${rule.dataClasses.join(' or ')}`)
  parts.push(rule.applications.length > 0 ? `Applications ${rule.applications.join(', ')}` : 'All applications')
  if (rule.providers.length > 0) parts.push(`provider ${rule.providers.join(', ')}`)
  else if (rule.providerKinds.length > 0) parts.push(`provider kind ${rule.providerKinds.join(', ')}`)
  else parts.push('any provider')
  return parts.join(', ')
}

function load(source: string): Document {
  return parseDocument(source)
}

/** Sets a field of one rule, or removes it when the value is empty. Comments stay. */
export function setField(source: string, index: number, path: string[], value: string | string[] | undefined): string {
  const doc = load(source)
  const full = ['policies', index, ...path]
  if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) {
    doc.deleteIn(full)
    // An empty when block is not valid, so a rule never keeps one.
    if (path[0] === 'when') {
      const when = doc.getIn(['policies', index, 'when'], true)
      if (when && typeof when === 'object' && 'items' in when && (when.items as unknown[]).length === 0) {
        doc.deleteIn(['policies', index, 'when'])
      }
    }
  } else {
    doc.setIn(full, value)
  }
  return String(doc)
}

/** Sets the action of a rule. Only a route action keeps a target. */
export function setAction(source: string, index: number, action: ActionId, target: string): string {
  const doc = load(source)
  doc.setIn(['policies', index, 'then', 'action'], action)
  if (action === 'route' && target) doc.setIn(['policies', index, 'then', 'target'], target)
  else doc.deleteIn(['policies', index, 'then', 'target'])
  return String(doc)
}

export interface NewRule {
  name: string
  detection?: string
  dataClass?: string
  provider?: string
  application?: string
  action: ActionId
  target?: string
  message?: string
}

export function addRule(source: string, rule: NewRule): string {
  const doc = load(source)
  const when: Record<string, string[]> = {}
  if (rule.detection) when.detection = [rule.detection]
  if (rule.dataClass) when.data_class = [rule.dataClass]
  if (rule.provider) when.provider = [rule.provider]
  if (rule.application) when.application = [rule.application]
  const then: Record<string, string> = { action: rule.action }
  if (rule.action === 'route' && rule.target) then.target = rule.target
  if (rule.message) then.message = rule.message
  const entry: Record<string, unknown> = { name: rule.name }
  if (Object.keys(when).length > 0) entry.when = when
  entry.then = then
  const current = doc.get('policies', true)
  if (isSeq(current) && current.items.length > 0) {
    doc.addIn(['policies'], doc.createNode(entry))
  } else {
    // An empty list is written as [], so it is replaced and not extended.
    doc.set('policies', doc.createNode([entry]))
  }
  return String(doc)
}

export const ruleNamePattern = /^[a-z0-9_]+$/

export const nameError = (name: string, taken: string[]): string | undefined => {
  if (!name) return 'Enter a name'
  if (!ruleNamePattern.test(name)) return 'Use lower case letters, numbers and underscores'
  if (taken.includes(name)) return 'A rule with this name exists'
  return undefined
}

/** App name as written in a policy, such as "Claims Assistant" to claims_assistant. */
export const applicationSlug = (name: string) =>
  name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
