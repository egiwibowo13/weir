import { describe, expect, it } from 'vitest'
import type { ApiKey } from './api'
import { keyStatus, parseLimit, parseTags } from './format'

const now = Date.parse('2026-12-15T12:00:00Z')
const key = { last_used_at: '2026-12-15T11:58:00Z', expires_at: null } as ApiKey

describe('format', () => {
  it('reads rate limits', () => {
    expect(parseLimit(' 400,000 ')).toBe(400000)
    expect(parseLimit('300 per minute')).toBe(300)
    expect(parseLimit('')).toBeNull()
    for (const text of ['0', '1.5', '10x', '2000000000']) expect(parseLimit(text)).toBeUndefined()
  })

  it('reads tags', () => {
    expect(parseTags('team: support, cost_center: CS01')).toEqual({ team: 'support', cost_center: 'CS01' })
    expect(parseTags('')).toEqual({})
    expect(parseTags('team')).toBeUndefined()
  })

  it('describes a key', () => {
    expect(keyStatus(key, 1480, now)).toEqual({ text: '1,480 requests in 24 h · used 2 min ago', warning: false })
    expect(keyStatus(key, 1, now).text).toBe('1 request in 24 h · used 2 min ago')
    expect(keyStatus({ ...key, expires_at: '2026-12-21T12:00:00Z' }, undefined, now)).toEqual({
      text: 'Expires in 6 days',
      warning: true,
    })
    expect(keyStatus({ ...key, expires_at: '2026-12-01T12:00:00Z' }, undefined, now).text).toBe('Expired')
  })
})
