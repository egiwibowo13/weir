import { describe, expect, it } from 'vitest'
import type { EventDetail } from './api'
import { detectedText, duration, reasons, tableTime } from './format'

describe('format', () => {
  it('names detections, custom ones included', () => {
    expect(detectedText([{ type: 'EMAIL', count: 2 }, { type: 'CUSTOM_MEMBER_NUMBER', count: 1 }])).toBe(
      'Email ×2, Member number ×1',
    )
  })

  it('writes durations', () => {
    expect([duration(null), duration(9), duration(1840)]).toEqual(['None', '9 ms', '1.84 s'])
  })

  it('adds the date to times of other days', () => {
    const now = new Date(2026, 11, 13, 12)
    expect(tableTime(new Date(2026, 11, 13, 10, 42, 11).toISOString(), now)).toBe('10:42:11')
    expect(tableTime(new Date(2026, 11, 12, 10, 42, 11).toISOString(), now)).toBe('12 Dec, 10:42:11')
  })

  it('explains a blocked request', () => {
    const event = {
      data_class: 'confidential',
      decision: 'blocked',
      detections: [{ type: 'SECRET_API_KEY', count: 1 }],
      matched_rules: ['block_secrets'],
      policy_version: 3,
      error_code: 'blocked_by_policy',
      warnings: [],
      model: null,
      route_name: null,
    } as unknown as EventDetail
    expect(reasons(event).map(({ text, code = '', after = '' }) => text + code + after)).toEqual([
      'Weir found API key. The request was classified as Confidential.',
      'Rule block_secrets matched, policy set default, version 3.',
      'The request did not reach a model.',
      'Error code blocked_by_policy.',
    ])
  })
})
