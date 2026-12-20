import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { choose } from '../../test/select'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

const base = { enabled: true, hits_24h: 1204, custom_id: null }
const detectors = [
  { ...base, detector_id: 'nik', name: 'NIK', pack: 'indonesia', method: 'Pattern and region code', data_class: 'confidential' },
  { ...base, detector_id: 'aws', name: 'AWS key', pack: 'secrets', method: 'Pattern', data_class: 'confidential', hits_24h: 3 },
]

function start(list: unknown[] | Response = detectors) {
  const writes: { path: string; body: unknown }[] = []
  stubFetch(async (request) => {
    const path = new URL(request.url).pathname
    if (request.method === 'PATCH') {
      writes.push({ path, body: await request.json() })
      return json({ ...detectors[0], enabled: false })
    }
    return list instanceof Response ? list : json({ data: list })
  })
  const router = createMemoryRouter(routes, { initialEntries: ['/detectors'] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return writes
}

describe('DetectorsPage', () => {
  it('lists detectors with hits and packs', async () => {
    start()
    expect(await screen.findByRole('rowheader', { name: /^NIK/ })).toBeTruthy()
    expect(screen.getByText('1,204')).toBeTruthy()
    expect(screen.getByText('Detector packs')).toBeTruthy()
  })

  it('locks secret detectors on', async () => {
    start()
    await screen.findByRole('rowheader', { name: /^AWS key/ })
    expect(screen.queryByRole('switch', { name: 'Enable AWS key' })).toBeNull()
    expect(screen.getByText('Secret detection is always on.')).toBeTruthy()
  })

  it('turns a detector off', async () => {
    const writes = start()
    await userEvent.click(await screen.findByRole('switch', { name: 'Enable NIK' }))
    await waitFor(() => expect(writes).toHaveLength(1))
    expect(writes[0]).toEqual({ path: '/admin/v1/detectors/nik', body: { enabled: false } })
  })

  it('changes the data class', async () => {
    const writes = start()
    await choose(userEvent, await screen.findByLabelText('Data class of NIK'), 'Restricted')
    await waitFor(() => expect(writes).toHaveLength(1))
    expect(writes[0]?.body).toEqual({ data_class: 'restricted' })
  })

  it('shows an empty state', async () => {
    start([])
    expect(await screen.findByText('No detectors yet')).toBeTruthy()
  })

  it('shows an error', async () => {
    start(json({ error: { code: 'forbidden', message: 'No access' } }, 403))
    expect(await screen.findByRole('alert')).toBeTruthy()
  })
})
