import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import { choose } from '../../test/select'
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

function start(body: unknown | Response = usage, extra?: (request: Request, url: URL) => Response | undefined) {
  const urls: URL[] = []
  stubFetch((request) => {
    const url = new URL(request.url)
    const handled = extra?.(request, url)
    if (handled) return handled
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
    await choose(userEvent, screen.getByLabelText('Range'), 'Last 7 days')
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

describe('cost and budget', () => {
  const priced = {
    ...usage,
    totals: { ...usage.totals, cost_usd: '4812.000000' },
    keys: [
      {
        ...key('k1', 'Production', 'Support Copilot', 512840),
        cost_usd: '2140.000000',
        budget: { monthly_limit_usd: '3000.000000', spent_usd: '2140.000000', alert_pct: 80 },
      },
      { ...key('k2', 'Claims prod', 'Claims Assistant', 274109), cost_usd: '310.000000' },
      key('k3', 'Local only', 'Internal Search', 1),
    ],
  }

  it('shows the cost of each key and of the range', async () => {
    start(priced)
    await screen.findByRole('rowheader', { name: /Production/ })
    expect(screen.getByText('Estimated cost')).toBeTruthy()
    expect(screen.getByText('$4,812')).toBeTruthy()
    expect(screen.getByText('$2,140 of $3,000')).toBeTruthy()
    expect(screen.getByRole('progressbar', { name: 'Budget spent' }).getAttribute('aria-valuenow')).toBe('71')
    expect(screen.getByText('$310, no budget')).toBeTruthy()
    // A model without a price has no cost, which is not the same as $0.
    expect(screen.getAllByText('No price set').length).toBeGreaterThan(0)
  })

  it('saves a budget for the key', async () => {
    const writes: { method: string; path: string; body: unknown }[] = []
    start(priced, (request, url) => {
      if (url.pathname === '/admin/v1/budgets' && request.method === 'GET') return json({ data: [], next_cursor: null })
      if (url.pathname.startsWith('/admin/v1/budgets/')) {
        return request.json().then((body) => {
          writes.push({ method: request.method, path: url.pathname, body })
          return json({})
        }) as unknown as Response
      }
      return undefined
    })
    await userEvent.click(await screen.findByRole('button', { name: 'Show details of Claims prod' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Set budget' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(screen.getByRole('button', { name: 'Save budget' }))
    expect(within(dialog).getByText('Enter an amount in USD, such as 3000')).toBeTruthy()
    expect(writes).toEqual([])

    await userEvent.type(screen.getByLabelText('Monthly budget'), '$1,500')
    await choose(userEvent, screen.getByLabelText('When the budget runs out'), 'Switch to local models')
    await choose(userEvent, screen.getByLabelText('Alert me at'), '90% of budget')
    await userEvent.click(screen.getByRole('button', { name: 'Save budget' }))
    await waitFor(() =>
      expect(writes).toEqual([
        {
          method: 'PUT',
          path: '/admin/v1/budgets/api_key/k2',
          body: { monthly_limit_usd: '1500', reset_day: 1, alert_pct: 90, on_exhaust: 'local', email_alerts: false },
        },
      ]),
    )
  })
})

describe('keysToCsv', () => {
  it('quotes values and neutralizes formulas', () => {
    const csv = keysToCsv([key('k1', '=SUM(A1)', 'Team, one', 1)])
    expect(csv).toContain("'=SUM(A1)")
    expect(csv).toContain('"Team, one"')
  })
})
