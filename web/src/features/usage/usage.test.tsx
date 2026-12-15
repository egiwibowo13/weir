import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { keysToCsv } from './format'
import { routes } from './routes'

const key = (id: string, name: string, application: string, requests: number) => ({
  api_key_id: id,
  name,
  prefix: 'wr_live_',
  last4: '3f9a',
  application_id: 'a1',
  application,
  requests,
  tokens_in: 361_000_000,
  tokens_out: 88_000,
  cost_usd: null,
  masked: 10,
  kept_local: 0,
  blocked: 2,
  rate_limited: 1,
  last_used_at: null,
  budget: null,
})

const usage = {
  totals: { requests: 1_210_000, tokens_in: 842_000_000, tokens_out: 196_000_000, cost_usd: null },
  keys: [key('k1', 'Production', 'Support Copilot', 512840), key('k2', 'Claims prod', 'Claims Assistant', 274109)],
  days: [
    { day: '2026-12-14', requests: 10, tokens_in: 5, tokens_out: 5, cost_usd: null },
    { day: '2026-12-15', requests: 20, tokens_in: 5, tokens_out: 5, cost_usd: null },
  ],
  models: [{ model_id: 'm1', model: 'Claude Sonnet 5.5', requests: 4, tokens_in: 1, tokens_out: 1, cost_usd: null }],
}

function start(body: unknown | Response = usage) {
  const urls: URL[] = []
  stubFetch((request) => {
    const url = new URL(request.url)
    if (url.pathname === '/admin/v1/applications') return json({ data: [{ id: 'a1', name: 'Support Copilot' }], next_cursor: null })
    urls.push(url)
    return body instanceof Response ? body : json(body)
  })
  const router = createMemoryRouter(routes, { initialEntries: ['/usage'] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return urls
}

describe('UsagePage', () => {
  it('shows totals and keys', async () => {
    start()
    expect(await screen.findByRole('rowheader', { name: /Production/ })).toBeTruthy()
    expect(screen.getByText('1.21M')).toBeTruthy()
    expect(screen.getByText('842M')).toBeTruthy()
    expect(screen.getByText('Across 2 keys')).toBeTruthy()
    expect(await screen.findByText('Claude Sonnet 5.5')).toBeTruthy()
  })

  it('asks again for another range', async () => {
    const urls = start()
    await screen.findByRole('rowheader', { name: /Production/ })
    await userEvent.selectOptions(screen.getByLabelText('Range'), '7d')
    await waitFor(() => expect(urls.some((url) => url.searchParams.get('range') === '7d')).toBe(true))
  })

  it('loads the details of the chosen key', async () => {
    const urls = start()
    await userEvent.click(await screen.findByRole('button', { name: 'Show details of Claims prod' }))
    await waitFor(() => expect(urls.some((url) => url.searchParams.get('api_key_id') === 'k2')).toBe(true))
  })

  it('shows an empty state', async () => {
    start({ ...usage, keys: [] })
    expect(await screen.findByText('No usage yet')).toBeTruthy()
  })

  it('shows an error', async () => {
    start(json({ error: { code: 'forbidden', message: 'No access' } }, 403))
    expect(await screen.findByRole('alert')).toBeTruthy()
  })
})

describe('keysToCsv', () => {
  it('quotes values and neutralizes formulas', () => {
    const csv = keysToCsv([key('k1', '=SUM(A1)', 'Team, one', 1)])
    expect(csv).toContain("'=SUM(A1)")
    expect(csv).toContain('"Team, one"')
  })
})
