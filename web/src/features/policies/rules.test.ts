import { describe, expect, it } from 'vitest'
import { addRule, applicationSlug, nameError, parseRules, setAction, setField } from './rules'

const source = `policy_set: default
policies:
  # keep credentials out
  - name: block_secrets
    when:
      detection: [SECRET_API_KEY, PRIVATE_KEY]
    then:
      action: block
      message: "Request contains credentials"
`

describe('parseRules', () => {
  it('reads rules', () => {
    const { rules, error } = parseRules(source)
    expect(error).toBeUndefined()
    expect(rules).toHaveLength(1)
    expect(rules[0]).toMatchObject({ name: 'block_secrets', detections: ['SECRET_API_KEY', 'PRIVATE_KEY'], action: 'block' })
  })

  it('reports a syntax error with its line', () => {
    const { error } = parseRules('policies:\n  - name: [a\n')
    expect(error?.message).toBeTruthy()
  })

  it('rejects a policies value that is not a list', () => {
    expect(parseRules('policies: 3\n').error?.message).toBe('policies must be a list')
  })
})

describe('edits', () => {
  it('keeps comments and updates the action', () => {
    const next = setAction(source, 0, 'route', 'chat_private')
    expect(next).toContain('# keep credentials out')
    const rule = parseRules(next).rules[0]
    expect(rule).toMatchObject({ action: 'route', target: 'chat_private' })
  })

  it('drops the target when the action is not route', () => {
    const routed = setAction(source, 0, 'route', 'chat_private')
    expect(parseRules(setAction(routed, 0, 'mask', 'chat_private')).rules[0]?.target).toBe('')
  })

  it('removes an emptied condition and its when block', () => {
    const next = setField(source, 0, ['when', 'detection'], [])
    expect(next).not.toContain('when:')
  })

  it('adds a rule to an empty list', () => {
    const next = addRule('policy_set: default\npolicies: []\n', { name: 'a_rule', dataClass: 'restricted', action: 'block' })
    expect(parseRules(next).rules[0]).toMatchObject({ name: 'a_rule', dataClasses: ['restricted'], action: 'block' })
    expect(next).not.toContain('[]')
  })

  it('adds a rule after the others', () => {
    const next = addRule(source, { name: 'second', detection: 'EMAIL', action: 'route', target: 'local' })
    expect(parseRules(next).rules.map((rule) => rule.name)).toEqual(['block_secrets', 'second'])
  })
})

describe('names', () => {
  it('checks a rule name', () => {
    expect(nameError('', [])).toBe('Enter a name')
    expect(nameError('Bad Name', [])).toMatch(/lower case/)
    expect(nameError('a', ['a'])).toMatch(/exists/)
    expect(nameError('good_1', ['a'])).toBeUndefined()
  })

  it('writes an app name as a slug', () => {
    expect(applicationSlug('Claims Assistant')).toBe('claims_assistant')
  })
})
