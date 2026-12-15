import { describe, expect, it } from 'vitest'
import type { Schemas } from '../../shared/api'
import { receivedText } from './requestStatus'

describe('receivedText', () => {
  it('counts types without a name as one entry', () => {
    const event = {
      decision: 'masked',
      detections: [
        { type: 'ID_NIK', count: 1 },
        { type: 'EMAIL', count: 1 },
        { type: 'ID_NPWP', count: 2 },
      ],
    } as Schemas['Event']

    expect(receivedText(event, 'balanced')).toBe(
      'First request received. Weir found 3 sensitive values and 1 email address. It was masked before it reached the model.',
    )
  })
})
