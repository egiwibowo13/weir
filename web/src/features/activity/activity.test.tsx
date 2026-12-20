import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import { choose } from '../../test/select'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

const event = {
  id: '01JF8Q2M7K4TAAAAAAAAAAAAAA',
  seq: 2,
  ts: '2026-12-13T10:42:11Z',
  kind: 'request',
  application_id: 'app1',
  application: 'Claims Assistant',
  data_class: 'restricted',
  decision: 'kept_local',
  detections: [{ type: 'ID_NIK', count: 1 }],
  matched_rules: ['restricted_stays_local'],
  model: 'Llama 3.3 70B',
  action: null,
  target_type: null,
  target_id: null,
  admin: null,
}

const adminEvent = {
  ...event,
  id: '01JF8Q2M7K4TBBBBBBBBBBBBBB',
  seq: 1,
  kind: 'admin',
  application_id: null,
  application: null,
  data_class: null,
  decision: null,
  detections: [],
  matched_rules: [],
  model: null,
  action: 'api_key_created',
  target_type: 'api_key',
  target_id: 'k1',
  admin: 'Ana',
}

const detail = {
  ...event,
  api_key_id: 'k1',
  api_key: 'Claims prod, ••••a51e',
  end_user_hash: '9c41aaaaaaaae07b',
  route_name: 'chat_private',
  provider: 'local',
  mode: 'strict',
  output_detections: [],
  policy_version: 3,
  tokens_in: 612,
  tokens_out: 248,
  cost_usd: null,
  latency_weir_ms: 9,
  latency_model_ms: 1840,
  status_code: 200,
  error_code: null,
  warnings: [],
  prev_hash: '7b21e4000000000000000000000000c9a530',
  hash: 'a3f9c200000000000000000000000081d07e',
}

interface Server {
  events?: (query: URLSearchParams) => Response
  detail?: () => Response
  verify?: () => Response
}

function start({
  events = () => json({ data: [event, adminEvent], next_cursor: null }),
  detail: detailAnswer = () => json(detail),
  verify: verifyAnswer = () => json({ ok: true, checked: 48210, first_bad_seq: null }),
}: Server = {}, path = '/activity') {
  const queries: URLSearchParams[] = []
  stubFetch((request) => {
    const url = new URL(request.url)
    if (url.pathname === '/admin/v1/events') {
      queries.push(url.searchParams)
      return events(url.searchParams)
    }
    if (url.pathname === '/admin/v1/events/verify') return verifyAnswer()
    if (url.pathname.startsWith('/admin/v1/events/')) return detailAnswer()
    if (url.pathname === '/admin/v1/applications') {
      return json({ data: [{ id: 'app1', name: 'Claims Assistant' }], next_cursor: null })
    }
    return json({ error: { code: 'not_found', message: 'Not found' } }, 404)
  })
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { queries, user: userEvent.setup() }
}

const disabled = (name: string) => screen.getByRole<HTMLButtonElement>('button', { name }).disabled

describe('ActivityPage', () => {
  it('lists requests and admin changes', async () => {
    start()
    const table = await screen.findByRole('table', { name: 'Events' })
    expect(within(table).getByText('NIK ×1')).toBeTruthy()
    expect(within(table).getByText('Kept local')).toBeTruthy()
    expect(within(table).getByText('API key created', { exact: false })).toBeTruthy()
    expect(await screen.findByText('Log integrity verified.')).toBeTruthy()
    expect(screen.getByText('48,210 events checked, chain unbroken.', { exact: false })).toBeTruthy()
    expect(screen.getByText('Showing 2 events. Select a time to see the event.')).toBeTruthy()
  })

  it('filters the list and the export', async () => {
    const { user, queries } = start()
    await screen.findByRole('table')
    await choose(user, screen.getByLabelText('Decision'), 'Blocked')
    await choose(user, screen.getByLabelText('Application'), 'Claims Assistant')
    await user.type(screen.getByLabelText('Search'), 'secrets')
    await waitFor(() => expect(queries.at(-1)?.get('q')).toBe('secrets'))
    expect(queries.at(-1)?.get('decision')).toBe('blocked')
    expect(screen.getByRole('link', { name: 'Export CSV' }).getAttribute('href')).toBe(
      '/admin/v1/events/export.csv?application_id=app1&decision=blocked&q=secrets',
    )
  })

  it('pages with cursors', async () => {
    const { user, queries } = start({
      events: (query) => json({ data: [event], next_cursor: query.get('cursor') ? null : 'c2' }),
    })
    await screen.findByRole('table')
    expect(disabled('Previous')).toBe(true)
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() => expect(disabled('Previous')).toBe(false))
    expect(queries.at(-1)?.get('cursor')).toBe('c2')
    expect(disabled('Next')).toBe(true)
    await user.click(screen.getByRole('button', { name: 'Previous' }))
    await waitFor(() => expect(disabled('Previous')).toBe(true))
  })

  it('waits for the search before paging', async () => {
    const { user, queries } = start({ events: () => json({ data: [event], next_cursor: 'c2' }) })
    await screen.findByRole('table')
    expect(disabled('Next')).toBe(false)
    await user.type(screen.getByLabelText('Search'), 'secrets')
    expect(disabled('Next')).toBe(true)
    await waitFor(() => expect(disabled('Next')).toBe(false))
    expect(queries.at(-1)?.get('q')).toBe('secrets')
  })

  it('shows the empty and filtered empty states', async () => {
    const { user } = start({ events: () => json({ data: [], next_cursor: null }) })
    expect(await screen.findByText('No events yet')).toBeTruthy()
    await choose(user, screen.getByLabelText('Data class'), 'Public')
    expect(await screen.findByText('No events match these filters')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(await screen.findByText('No events yet')).toBeTruthy()
  })

  it('shows an error with a retry', async () => {
    start({ events: () => json({ error: { code: 'validation_failed', message: 'Check the fields' } }, 400) })
    expect((await screen.findByRole('alert')).textContent).toContain('Check the fields')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })

  it('opens the details of an event and copies them', async () => {
    const { user } = start()
    const table = await screen.findByRole('table')
    await user.click(within(table).getAllByRole('link')[0]!)
    const drawer = await screen.findByRole('dialog')
    expect(await within(drawer).findByText('Claims prod, ••••a51e')).toBeTruthy()
    expect(within(drawer).getByRole('heading', { name: 'Kept local' })).toBeTruthy()
    expect(within(drawer).getByText('hashed 9c41…e07b')).toBeTruthy()
    expect(within(drawer).getByText('1.84 s')).toBeTruthy()
    expect(within(drawer).getByText('612 / 248')).toBeTruthy()
    expect(within(drawer).getByText('a3f9c2…81d07e')).toBeTruthy()
    expect(within(drawer).getByRole('link', { name: 'Open rule' }).getAttribute('href')).toBe('/policies')
    await user.click(within(drawer).getByRole('button', { name: 'Copy as JSON' }))
    expect(await within(drawer).findByText('Copied')).toBeTruthy()
    await expect(navigator.clipboard.readText()).resolves.toContain('"route_name": "chat_private"')
    await user.click(within(drawer).getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('warns when the chain is broken and marks the event', async () => {
    const { user } = start({ verify: () => json({ ok: false, checked: 10, first_bad_seq: 2 }) })
    expect(await screen.findByText('The chain breaks at event 2.')).toBeTruthy()
    const table = await screen.findByRole('table')
    await user.click(within(table).getAllByRole('link')[0]!)
    const drawer = await screen.findByRole('dialog')
    expect(await within(drawer).findByText('Chain broken here or before')).toBeTruthy()
  })

  it('shows the event as verified and verifies again', async () => {
    let calls = 0
    const { user } = start({
      verify: () => {
        calls += 1
        return json({ ok: true, checked: 2, first_bad_seq: null })
      },
    })
    await screen.findByText('Log integrity verified.')
    await user.click(screen.getByRole('button', { name: 'Verify again' }))
    await waitFor(() => expect(calls).toBe(2))
    const table = await screen.findByRole('table')
    await user.click(within(table).getAllByRole('link')[0]!)
    const drawer = await screen.findByRole('dialog')
    expect(await within(drawer).findByText('Verified')).toBeTruthy()
  })

  it('says when the check cannot run', async () => {
    start({ verify: () => json({ error: { code: 'internal', message: 'Failed' } }, 500) })
    expect(await screen.findByText('The check could not run.', { exact: false })).toBeTruthy()
  })

  it('says when an event does not exist', async () => {
    start({ detail: () => json({ error: { code: 'not_found', message: 'Event not found' } }, 404) }, '/activity/nope')
    expect(await screen.findByText('Event not found')).toBeTruthy()
  })
})
