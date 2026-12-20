import { QueryClientProvider } from '@tanstack/react-query'
import userEvent from '@testing-library/user-event'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { choose } from '../../test/select'
import { json, stubFetch } from '../../test/fetch'
import type { Overview } from './api'
import { change, detectionName, protectedShare } from './format'
import { routes } from './routes'

const metric = (value: number, previous = 0) => ({ value, previous })

const overview: Overview = {
  has_requests: true,
  requests: metric(1120, 1000),
  protected: metric(150),
  kept_local: metric(40),
  blocked: metric(10),
  estimated_cost_usd: null,
  traffic: Array.from({ length: 24 }, (_, hour) => ({
    start: new Date(Date.UTC(2026, 11, 14, 12 + hour)).toISOString(),
    allowed: hour === 3 ? 850 : 0,
    masked: hour === 3 ? 100 : 0,
    kept_local: hour === 3 ? 40 : 0,
    blocked: hour === 3 ? 10 : 0,
  })),
  top_detections: [{ type: 'EMAIL', count: 2840, data_class: 'confidential' }],
  recent: [
    {
      event_id: 'e1',
      ts: '2026-12-15T10:42:18Z',
      application: 'Claims Assistant',
      data_class: 'restricted',
      decision: 'kept_local',
      model: 'Llama 3.3 70B on Ollama',
    },
  ],
  providers: [{ id: 'p1', slug: 'anthropic', health: 'slow', latency_ms: 1900 }],
  overhead_p95_ms: 11,
}

const empty: Overview = {
  ...overview,
  has_requests: false,
  requests: metric(0),
  protected: metric(0),
  kept_local: metric(0),
  blocked: metric(0),
  top_detections: [],
  recent: [],
  overhead_p95_ms: null,
}

const app = { id: 'app1', name: 'Support Copilot', mode: 'monitor' }

function start(answer: (url: URL) => Response, apps: unknown[] = [app]) {
  stubFetch((request) => {
    const url = new URL(request.url)
    if (url.pathname === '/admin/v1/applications') return json({ data: apps, next_cursor: null })
    return answer(url)
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={createMemoryRouter(routes, { initialEntries: ['/'] })} />
    </QueryClientProvider>,
  )
}

describe('Overview', () => {
  it('shows the numbers of the range', async () => {
    const asked: string[] = []
    start((url) => {
      asked.push(url.searchParams.get('range') ?? '')
      return json(overview)
    })

    const numbers = await screen.findByRole('region', { name: 'Key numbers' })
    expect(within(numbers).getByText('1,120')).toBeTruthy()
    expect(within(numbers).getByText('12% more than yesterday')).toBeTruthy()
    expect(within(numbers).getByText('15% were protected')).toBeTruthy()
    expect(within(numbers).queryByText('Estimated spend')).toBeNull()
    expect(screen.getByRole('img', { name: /850 allowed, 100 masked, 40 kept local, 10 blocked/ })).toBeTruthy()
    expect(screen.getByText('Email address')).toBeTruthy()
    expect(screen.getByText('Llama 3.3 70B on Ollama')).toBeTruthy()
    expect(screen.getByText('Slow, 1.9 s')).toBeTruthy()
    expect(screen.getByText(/11 ms at p95, well within/)).toBeTruthy()

    await choose(userEvent.setup(), screen.getByLabelText('Range'), 'Last 7 days')
    await screen.findByText('How your AI traffic was governed in the last 7 days')
    await expect.poll(() => asked).toContain('7d')
  })

  it('shows open alerts and resolves one', async () => {
    let open = [
      { id: 'a1', kind: 'provider_down', severity: 'critical', message: 'Anthropic is down', ref_type: 'provider', ref_id: 'p1', resolved_at: null, created_at: '2026-12-15T10:00:00Z' },
    ]
    const resolved: string[] = []
    start((url) => {
      if (url.pathname === '/admin/v1/alerts') return json({ data: open, next_cursor: null })
      if (url.pathname === '/admin/v1/alerts/a1/resolve') {
        resolved.push('a1')
        open = []
        return json({ ...open, id: 'a1' })
      }
      return json(overview)
    })

    const banner = await screen.findByRole('region', { name: 'Open alerts' })
    expect(within(banner).getByText('Anthropic is down')).toBeTruthy()
    fireEvent.click(within(banner).getByRole('button', { name: 'Resolve' }))
    await expect.poll(() => resolved).toEqual(['a1'])
    await expect.poll(() => screen.queryByRole('region', { name: 'Open alerts' })).toBeNull()
  })

  it('dims the old numbers while another range loads', async () => {
    let release = () => {}
    const held = new Promise<void>((resolve) => (release = resolve))
    stubFetch(async (request) => {
      if (new URL(request.url).searchParams.get('range') === '7d') await held
      return json(overview)
    })
    render(
      <QueryClientProvider client={createQueryClient()}>
        <RouterProvider router={createMemoryRouter(routes, { initialEntries: ['/'] })} />
      </QueryClientProvider>,
    )
    const stale = () => screen.getByRole('region', { name: 'Key numbers' }).parentElement?.getAttribute('aria-busy')

    await screen.findByRole('region', { name: 'Key numbers' })
    expect(stale()).toBe('false')
    await choose(userEvent.setup(), screen.getByLabelText('Range'), 'Last 7 days')
    await expect.poll(stale).toBe('true')
    release()
    await expect.poll(stale).toBe('false')
  })

  it('names a day after the date it ends on', async () => {
    const now = new Date(2026, 11, 15, 12)
    const day = 24 * 60 * 60 * 1000
    const traffic = Array.from({ length: 7 }, (_, index) => ({
      start: new Date(now.getTime() - (7 - index) * day).toISOString(),
      allowed: index === 6 ? 5 : 0,
      masked: 0,
      kept_local: 0,
      blocked: 0,
    }))
    start(() => json({ ...overview, traffic }))

    const chart = await screen.findByRole('img', { name: /Busiest 24 hours: Dec 14, 12:00 to Dec 15, 12:00/ })
    expect((chart.lastElementChild as HTMLElement).title).toContain('Dec 14, 12:00 to Dec 15, 12:00: 5 allowed')
    expect(chart.nextElementSibling?.textContent).toBe('Dec 9Dec 10Dec 12Dec 14Now')
  })

  it('shows how to get started before the first request', async () => {
    start(() => json(empty))

    expect(await screen.findByRole('heading', { name: 'Welcome to Weir' })).toBeTruthy()
    expect(await screen.findByText('2 of 4 done')).toBeTruthy()
    expect(screen.getByText('Anthropic is connected')).toBeTruthy()
    expect(screen.getByText('Support Copilot, Monitor mode')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Get a key' }).getAttribute('href')).toBe('/applications/app1')
    expect(screen.getByRole('status').textContent).toContain('Waiting for the first request')
  })

  it('offers the steps that are left', async () => {
    start(() => json({ ...empty, providers: [] }), [])

    expect(await screen.findByText('0 of 4 done')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Open Providers' })).toBeTruthy()
    expect(screen.getByRole('link', { name: 'New application' })).toBeTruthy()
  })

  it('says when it cannot load', async () => {
    start(() => json({ error: { code: 'internal_error', message: 'Internal error' } }, 500))

    expect((await screen.findByRole('alert', {}, { timeout: 5000 })).textContent).toContain('Internal error')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })
})

describe('format', () => {
  it('compares with the range before', () => {
    expect(change(metric(90, 100), '24h')).toBe('10% fewer than yesterday')
    expect(change(metric(100, 100), '7d')).toBe('Same as the previous 7 days')
    expect(change(metric(5), '30d')).toBe('No requests in the previous 30 days')
  })

  it('has no share without requests', () => {
    expect(protectedShare({ ...overview, traffic: [] })).toBeNull()
  })

  it('names custom detectors after their ID', () => {
    expect(detectionName('CUSTOM_MEMBER_NUMBER')).toBe('Member number')
  })
})
