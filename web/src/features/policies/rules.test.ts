import { describe, expect, it } from 'vitest'
import { addRule, applicationSlug, nameError, parseRules, removeRule, ruleSummary, scopeNote, setAction, setField } from './rules'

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

describe('removeRule', () => {
  it('takes one rule out and keeps the others', () => {
    const two = addRule(source, { name: 'second', detection: 'EMAIL', action: 'mask' })
    expect(parseRules(removeRule(two, 0)).rules.map((rule) => rule.name)).toEqual(['second'])
  })

  it('leaves an empty list that still parses', () => {
    const next = removeRule(source, 0)
    expect(parseRules(next)).toEqual({ rules: [] })
    expect(next).toContain('policies: []')
  })
})

describe('ruleSummary', () => {
  const nameOf = (id: string) => (id === 'PHONE' ? 'Phone' : id)

  it('reads a rule as a sentence', () => {
    const rule = parseRules(addRule(source, { name: 'x', detection: 'PHONE', provider: 'openai', application: 'support_bot', action: 'mask' })).rules[1]
    expect(rule && ruleSummary(rule, nameOf)).toBe('If a request has Phone, to openai')
    expect(rule?.applications).toEqual(['support_bot'])
  })

  it('says every request when there is no condition', () => {
    const rule = parseRules(addRule('policy_set: default\npolicies: []\n', { name: 'all', action: 'allow' })).rules[0]
    expect(rule && ruleSummary(rule, nameOf)).toBe('Every request')
  })

  it('joins several detections with or', () => {
    const rule = parseRules(source).rules[0]
    expect(rule && ruleSummary(rule, nameOf)).toBe('If a request has SECRET_API_KEY or PRIVATE_KEY')
  })
})

describe('addRule with applications', () => {
  it('writes several applications', () => {
    const next = addRule('policy_set: default\npolicies: []\n', { name: 'two', applications: ['a_app', 'b_app'], action: 'allow' })
    expect(parseRules(next).rules[0]?.applications).toEqual(['a_app', 'b_app'])
  })
})

describe('addRule with lists', () => {
  it('writes several detections and classes', () => {
    const next = addRule('policy_set: default\npolicies: []\n', {
      name: 'many',
      detections: ['A', 'B'],
      dataClasses: ['confidential', 'restricted'],
      action: 'block',
      message: 'No',
    })
    expect(parseRules(next).rules[0]).toMatchObject({ detections: ['A', 'B'], dataClasses: ['confidential', 'restricted'], message: 'No' })
  })
})

describe('scopeNote', () => {
  it('says a mask about detections changes only those', () => {
    expect(scopeNote('mask', true)).toMatch(/Only the listed detections/)
    expect(scopeNote('allow', true)).toMatch(/follows the mode/)
  })

  it('says a block or route reaches the whole request', () => {
    expect(scopeNote('block', true)).toMatch(/whole request/)
    expect(scopeNote('route', true)).toMatch(/whole request/)
  })

  it('stays quiet without detections', () => {
    expect(scopeNote('mask', false)).toBeUndefined()
  })
})
