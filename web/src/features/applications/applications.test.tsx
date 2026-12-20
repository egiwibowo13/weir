import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

const app = {
  id: 'app1',
  project_id: 'p1',
  name: 'Support Copilot',
  mode: 'balanced',
  default_route_id: 'r1',
  rpm_limit: 600,
  tpm_limit: 1_000_000,
  tags: { team: 'support' },
  key_count: 1,
  created_at: '2026-12-02T10:00:00Z',
  updated_at: '2026-12-02T10:00:00Z',
}

const key = {
  id: 'key1',
  application_id: 'app1',
  name: 'Production',
  kind: 'live',
  prefix: 'wr_live_8f3a',
  last4: '3f9a',
  rpm_limit: null,
  expires_at: null,
  last_used_at: null,
  revoked_at: null,
  created_at: '2026-12-02T10:00:00Z',
}

const usage = {
  totals: { requests: 200, tokens_in: 0, tokens_out: 0, cost_usd: null },
  keys: [
    { api_key_id: 'key1', application_id: 'app1', requests: 220, masked: 30, kept_local: 4, blocked: 2, rate_limited: 20 },
  ],
  days: [],
  models: [],
}

const provider = {
  id: 'prov1',
  slug: 'anthropic',
  kind: 'anthropic',
  base_url: null,
  has_credentials: true,
  posture: { location: 'US', zero_retention: 'enabled', training_use: 'no', source_url: null, verified_at: null, verified_by: null },
  health: 'healthy',
  health_checked_at: null,
  health_latency_ms: null,
  enabled: true,
  managed_by_file: false,
}

const model = {
  id: 'm1',
  slug: 'claude',
  provider_id: 'prov1',
  provider_model: 'claude-sonnet',
  display_name: 'Claude Sonnet',
  max_class: 'internal',
  price_in_per_mtok: null,
  price_out_per_mtok: null,
  latency_p95_ms: null,
  enabled: true,
  managed_by_file: false,
}

const fallbackModel = { ...model, id: 'm2', slug: 'haiku', provider_model: 'claude-haiku', display_name: 'Claude Haiku' }

const route = {
  id: 'r1',
  name: 'support-copilot',
  primary_model_id: 'm1',
  fallback_model_id: null,
  timeout_ms: 30000,
  max_retries: 2,
  used_by: ['Support Copilot'],
  requests_24h: 0,
  enabled: true,
  managed_by_file: false,
}

const setupOf = (over: Record<string, unknown> = {}) => ({
  application: app,
  route,
  primary_model: model,
  fallback_model: null,
  provider,
  route_shared_with: [],
  provider_shared_with: [],
  model_shared_with: [],
  ...over,
})

const notFound = () => json({ error: { code: 'not_found', message: 'Not found' } }, 404)
const page = (data: unknown[]) => json({ data, next_cursor: null })

interface Server {
  apps?: unknown[]
  keys?: unknown[]
  usage?: () => Response
  setup?: () => Response
  routes?: unknown[]
  path?: string
  write?: (method: string, path: string, body: unknown) => Response | Promise<Response>
}

/** Renders the page against a fake admin API and records what it changes. */
function start({
  apps = [app],
  keys = [key],
  usage: usageAnswer = () => json(usage),
  setup = () => json(setupOf()),
  routes: routeList = [route],
  path: startPath = '/applications/app1',
  write,
}: Server = {}) {
  const writes: { method: string; path: string; body: unknown }[] = []
  stubFetch(async (request) => {
    const path = new URL(request.url).pathname.replace('/admin/v1', '')
    if (request.method !== 'GET') {
      const text = await request.text()
      const body: unknown = text ? JSON.parse(text) : undefined
      writes.push({ method: request.method, path, body })
      return write?.(request.method, path, body) ?? notFound()
    }
    if (path === '/applications') return page(apps)
    if (path === '/applications/app1/keys') return page(keys)
    if (path === '/applications/app1/setup') return setup()
    if (path === '/routes') return page(routeList)
    if (path === '/models') return page([model, fallbackModel])
    if (path === '/providers') return page([provider])
    if (path === '/usage') return usageAnswer()
    return notFound()
  })
  const router = createMemoryRouter(routes, { initialEntries: [startPath] })
  const queryClient = createQueryClient()
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { writes, router, queryClient, user: userEvent.setup() }
}

describe('Applications', () => {
  it('lists applications with their traffic and keys', async () => {
    start({ path: '/applications' })

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    expect(row.textContent).toContain('Balanced')
    expect(row.textContent).toContain('600 per minute')
    await waitFor(() => expect(row.textContent).toContain('220'))
    // 36 of the 200 requests that were not rate limited.
    expect(row.textContent).toContain('18%')
  })

  it('shows the keys of an application with their traffic', async () => {
    start()
    expect(await screen.findByText('wr_live_••••3f9a')).toBeTruthy()
    expect(await screen.findByText('220 requests in 24 h · never used')).toBeTruthy()
  })

  it('shows no share for an application without traffic', async () => {
    start({ path: '/applications', usage: () => json({ ...usage, keys: [] }) })

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    await waitFor(() => expect(row.textContent).toContain('No data'))
    expect(row.textContent).not.toContain('%')
  })

  it('works without usage numbers', async () => {
    start({ path: '/applications', usage: notFound })

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    await waitFor(() => expect(row.textContent).toContain('Not available'))
  })

  it('shows an empty state', async () => {
    start({ apps: [], path: '/applications' })
    expect(await screen.findByText('No applications yet')).toBeTruthy()
  })

  it('offers a retry when the list cannot be loaded', async () => {
    stubFetch(() => json({ error: { code: 'forbidden', message: 'You cannot see this' } }, 403))
    const router = createMemoryRouter(routes, { initialEntries: ['/applications'] })
    render(
      <QueryClientProvider client={createQueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
    expect((await screen.findByRole('alert')).textContent).toContain('You cannot see this')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })

  it('connects an application to a provider and opens it after the key is seen', async () => {
    const connection = {
      application: { ...app, id: 'app2', name: 'Claims' },
      provider: { id: 'prov1', slug: 'anthropic', kind: 'anthropic' },
      model: { id: 'm1', slug: 'claude' },
      route: { id: 'r2', name: 'claims' },
      key: { id: 'k2', name: 'Default', kind: 'live', prefix: 'wr_live_aa', key: 'wr_live_aa_secret' },
    }
    const { writes, router, user } = start({ path: '/applications', write: () => json(connection, 201) })
    await user.click(await screen.findByRole('button', { name: 'New application' }))
    const dialog = within(screen.getByRole('dialog', { name: 'New application' }))

    await user.click(dialog.getByRole('button', { name: 'Create application' }))
    expect(dialog.getByText('Enter a name')).toBeTruthy()
    expect(dialog.getByText('Enter a model name')).toBeTruthy()
    expect(writes).toHaveLength(0)

    await user.type(dialog.getByLabelText('Name'), 'Claims')
    expect(dialog.getByText('Enter the API key')).toBeTruthy()
    await user.type(dialog.getByLabelText('API key'), 'sk-ant-test')
    await user.type(dialog.getByLabelText('Model name'), 'claude-sonnet')
    await user.selectOptions(dialog.getByLabelText('Privacy mode'), 'strict')
    await user.click(dialog.getByRole('button', { name: 'Create application' }))

    const shown = within(await screen.findByRole('dialog', { name: 'Your new key' }))
    expect(shown.getByText('wr_live_aa_secret')).toBeTruthy()
    expect(shown.getByText(/Weir created the route claims/)).toBeTruthy()
    expect(writes[0]).toEqual({
      method: 'POST',
      path: '/connections',
      body: {
        application_name: 'Claims',
        provider_kind: 'anthropic',
        model: 'claude-sonnet',
        mode: 'strict',
        api_key: 'sk-ant-test',
      },
    })
    await user.click(shown.getByRole('button', { name: 'Done' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/applications/app2'))
  })

  it('shows a failed connection on the dialog', async () => {
    const { user } = start({
      path: '/applications',
      write: () => json({ error: { code: 'conflict', message: 'The provider could not be used' } }, 409),
    })
    await user.click(await screen.findByRole('button', { name: 'New application' }))
    const dialog = within(screen.getByRole('dialog'))
    await user.type(dialog.getByLabelText('Name'), 'Support Copilot')
    await user.type(dialog.getByLabelText('API key'), 'sk-ant-test')
    await user.type(dialog.getByLabelText('Model name'), 'claude')
    await user.click(dialog.getByRole('button', { name: 'Create application' }))

    expect((await dialog.findByRole('alert')).textContent).toBe('The provider could not be used')
  })

  it('sends only the changed settings', async () => {
    const { writes, user } = start({ write: () => json(app) })
    await user.click(await screen.findByRole('button', { name: 'Edit settings' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Edit Support Copilot' }))
    await user.clear(dialog.getByLabelText('Tag requests with'))
    await user.click(dialog.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([{ method: 'PATCH', path: '/applications/app1', body: { tags: {} } }])
  })

  it('asks again before it deletes', async () => {
    const { writes, user } = start({ write: () => new Response(null, { status: 204 }) })
    await user.click(await screen.findByRole('button', { name: 'Edit settings' }))
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    expect(writes).toHaveLength(0)
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Keep application' }))

    await user.click(screen.getByRole('button', { name: 'Keep application' }))
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Delete' }))

    await user.click(screen.getByRole('button', { name: 'Delete' }))
    await user.click(screen.getByRole('button', { name: 'Delete now' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes[0]).toMatchObject({ method: 'DELETE', path: '/applications/app1' })
  })

  it('changes the privacy mode', async () => {
    const { writes, user } = start({ write: () => json({ ...app, mode: 'strict' }) })
    const group = within(await screen.findByRole('group', { name: 'Privacy mode' }))
    await user.click(group.getByRole('button', { name: 'Strict' }))

    await waitFor(() => expect(writes).toEqual([{ method: 'PATCH', path: '/applications/app1', body: { mode: 'strict' } }]))
  })

  it('shows a new key once and forgets it', async () => {
    const secret = 'wr_live_abcdefgh12345678'
    const { writes, queryClient, user } = start({
      write: () => json({ ...key, id: 'key2', name: 'Mobile app', prefix: 'wr_live_abcd', key: secret }, 201),
    })
    await user.click(await screen.findByRole('button', { name: 'Create key' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Create API key' }))
    await user.type(dialog.getByLabelText('Key name'), 'Mobile app')
    await user.selectOptions(dialog.getByLabelText('Expires'), '')
    await user.type(dialog.getByLabelText('Rate limit'), '300 per minute')
    await user.click(dialog.getByRole('button', { name: 'Create key' }))

    expect(await screen.findByText(secret)).toBeTruthy()
    expect(writes[0]!.body).toEqual({ name: 'Mobile app', kind: 'live', rpm_limit: 300, expires_at: null })
    await user.click(screen.getByRole('button', { name: 'Copy' }))
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeTruthy()
    expect(await navigator.clipboard.readText()).toBe(secret)

    await user.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByText(secret)).toBeNull()
    await waitFor(() => expect(queryClient.getMutationCache().getAll()).toHaveLength(0))
  })

  it('cannot be closed while a key is being created, nor by Escape once it shows', async () => {
    let answer: (response: Response) => void = () => {}
    const { writes, user } = start({ write: () => new Promise<Response>((resolve) => (answer = resolve)) })
    /** What the browser sends for Escape. False when the page refused it. */
    const escape = () => {
      const dialog = screen.getByRole('dialog')
      const keyAllowed = fireEvent.keyDown(dialog, { key: 'Escape' })
      fireEvent(dialog, new Event('cancel', { cancelable: true }))
      return keyAllowed
    }

    await user.click(await screen.findByRole('button', { name: 'Create key' }))
    const dialog = within(screen.getByRole('dialog'))
    await user.type(dialog.getByLabelText('Key name'), 'Mobile app')
    await user.click(dialog.getByRole('button', { name: 'Create key' }))
    await waitFor(() => expect(writes).toHaveLength(1))

    expect(dialog.getByRole('button', { name: 'Close' })).toHaveProperty('disabled', true)
    expect(dialog.getByRole('button', { name: 'Cancel' })).toHaveProperty('disabled', true)
    expect(escape()).toBe(false)
    expect(screen.getByRole('dialog', { name: 'Create API key' })).toBeTruthy()

    answer(json({ ...key, id: 'key2', name: 'Mobile app', key: 'wr_live_abcdefgh12345678' }, 201))
    const copy = await screen.findByRole('button', { name: 'Copy' })
    expect(document.activeElement).toBe(copy)
    expect(escape()).toBe(false)
    expect(screen.getByRole('dialog', { name: 'Your new key' })).toBeTruthy()

    await user.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('revokes a key only after its name is typed', async () => {
    const { writes, user } = start({ write: () => json({ ...key, revoked_at: '2026-12-15T10:00:00Z' }) })
    await user.click(await screen.findByRole('button', { name: 'Revoke Production' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Revoke this key?' }))
    const confirm = dialog.getByRole('button', { name: 'Revoke key' })
    expect(confirm).toHaveProperty('disabled', true)

    await user.type(dialog.getByRole('textbox'), 'Production')
    await user.click(confirm)

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([{ method: 'POST', path: '/keys/key1/revoke', body: undefined }])
  })

  it('shows every section of the setup with the route name as the model', async () => {
    start({ setup: () => json(setupOf({ fallback_model: fallbackModel, route: { ...route, fallback_model_id: 'm2' } })) })

    expect(await screen.findByRole('heading', { name: 'Support Copilot' })).toBeTruthy()
    for (const title of ['Overview', 'Privacy', 'Model', 'Provider', 'API keys', 'Limits', 'Quick start']) {
      expect(screen.getByRole('heading', { name: title })).toBeTruthy()
    }
    const model = screen.getByRole('region', { name: 'Model' })
    expect(within(model).getByText('Claude Haiku (claude-haiku)')).toBeTruthy()
    expect(within(model).getByText('30 s')).toBeTruthy()
    const limits = screen.getByRole('region', { name: 'Limits' })
    expect(within(limits).getByText('600')).toBeTruthy()
    expect(within(limits).getByText('1,000,000')).toBeTruthy()
    expect(screen.getByRole('region', { name: 'Sample request' }).textContent).toContain('model="support-copilot"')
    expect(screen.getByText(/Weir adds a number/)).toBeTruthy()
  })

  it('offers a retry when the setup cannot be loaded', async () => {
    start({ setup: notFound })
    expect((await screen.findByRole('alert')).textContent).toContain('Not found')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })

  it('changes the route of the application', async () => {
    const { writes, user } = start({ write: () => json(route) })
    await user.click(await screen.findByRole('button', { name: 'Edit model settings' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Route support-copilot' }))
    await waitFor(() => expect(dialog.getByLabelText('Fallback')).toBeTruthy())
    await user.selectOptions(dialog.getByLabelText('Fallback'), 'm2')
    await user.clear(dialog.getByLabelText('Timeout'))
    await user.type(dialog.getByLabelText('Timeout'), '45 s')
    await user.clear(dialog.getByLabelText('Retries'))
    await user.type(dialog.getByLabelText('Retries'), '4')
    await user.click(dialog.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([
      { method: 'PATCH', path: '/routes/r1', body: { fallback_model_id: 'm2', timeout_ms: 45000, max_retries: 4 } },
    ])
  })

  it('checks the route values before saving', async () => {
    const { writes, user } = start()
    await user.click(await screen.findByRole('button', { name: 'Edit model settings' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Route support-copilot' }))
    await waitFor(() => expect(dialog.getByLabelText('Retries')).toBeTruthy())
    await user.clear(dialog.getByLabelText('Retries'))
    await user.type(dialog.getByLabelText('Retries'), '99')
    await user.click(dialog.getByRole('button', { name: 'Save changes' }))

    expect(dialog.getByText('Enter a number from 0 to 10')).toBeTruthy()
    expect(writes).toHaveLength(0)
  })

  it('shows a shared route and gives the application its own', async () => {
    const shared = setupOf({ route_shared_with: ['Claims', 'Billing'] })
    const { writes, user } = start({ setup: () => json(shared), write: () => json({ ...route, id: 'r9' }) })

    expect(await screen.findByText('Shared with 2 apps')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Use its own route' }))
    await waitFor(() => expect(writes).toEqual([{ method: 'POST', path: '/applications/app1/own-route', body: undefined }]))
  })

  it('shows a route from the file as read only', async () => {
    start({ setup: () => json(setupOf({ route: { ...route, managed_by_file: true } })) })

    const section = await screen.findByRole('region', { name: 'Model' })
    expect(within(section).getByText('Set in weir.yaml')).toBeTruthy()
    expect(within(section).queryByRole('button', { name: 'Edit model settings' })).toBeNull()
    expect(within(section).queryByRole('button', { name: 'Use its own route' })).toBeNull()
  })

  it('says the key is only used by this application before it changes', async () => {
    const { writes, user } = start({ write: () => json(provider) })
    await user.click(await screen.findByRole('button', { name: 'Change API key' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Change API key' }))

    expect(dialog.getByText('This key is only used by this application.')).toBeTruthy()

    await user.click(dialog.getByRole('button', { name: 'Save key' }))
    expect(dialog.getByText('Enter the new key')).toBeTruthy()
    expect(writes).toHaveLength(0)

    await user.type(dialog.getByLabelText('New API key'), 'sk-new')
    await user.click(dialog.getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([{ method: 'PATCH', path: '/providers/prov1', body: { api_key: 'sk-new' } }])
  })

  it('shows a shared provider and gives the application its own key', async () => {
    const shared = setupOf({ provider_shared_with: ['Claims', 'Billing'] })
    const { writes, user } = start({ setup: () => json(shared), write: () => json({ provider, model, route }) })

    const section = await screen.findByRole('region', { name: 'Provider' })
    expect(within(section).getByText('Shared with 2 apps')).toBeTruthy()
    await user.click(within(section).getByRole('button', { name: 'Use its own key' }))
    await waitFor(() =>
      expect(writes).toEqual([{ method: 'POST', path: '/applications/app1/own-provider', body: undefined }]),
    )
  })

  it('does not offer a key change for a provider from the file', async () => {
    start({ setup: () => json(setupOf({ provider: { ...provider, managed_by_file: true } })) })
    const section = await screen.findByRole('region', { name: 'Provider' })
    expect(within(section).getByText('Set in weir.yaml')).toBeTruthy()
    expect(within(section).queryByRole('button', { name: 'Change API key' })).toBeNull()
  })

  it('changes the highest data class of the model', async () => {
    const { writes, user } = start({ write: () => json({ ...model, max_class: 'confidential' }) })
    await user.selectOptions(await screen.findByLabelText('Highest data class for the model'), 'confidential')
    await waitFor(() => expect(writes).toEqual([{ method: 'PATCH', path: '/models/m1', body: { max_class: 'confidential' } }]))
  })

  it('changes the limits', async () => {
    const { writes, user } = start({ write: () => json(app) })
    await user.click(await screen.findByRole('button', { name: 'Edit limits' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Edit limits' }))
    await user.clear(dialog.getByLabelText('Requests per minute'))
    await user.clear(dialog.getByLabelText('Tokens per minute'))
    await user.type(dialog.getByLabelText('Tokens per minute'), '50000')
    await user.click(dialog.getByRole('button', { name: 'Save limits' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([
      { method: 'PATCH', path: '/applications/app1', body: { rpm_limit: null, tpm_limit: 50000 } },
    ])
  })
})
