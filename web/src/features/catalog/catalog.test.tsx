import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { paths } from '../../shared/paths'
import { json, stubFetch } from '../../test/fetch'
import { parseRetries, parseTimeout, providerName } from './format'
import { routes } from './routes'

const provider = {
  id: 'p1',
  slug: 'openai',
  kind: 'openai',
  base_url: null,
  has_credentials: true,
  posture: {
    location: 'Cloud, US',
    zero_retention: 'not_set',
    training_use: 'no',
    source_url: null,
    verified_at: null,
    verified_by: null,
  },
  health: 'healthy',
  health_checked_at: null,
  health_latency_ms: null,
  enabled: true,
  managed_by_file: false,
}

const model = {
  id: 'm1',
  slug: 'fast',
  provider_id: 'p1',
  provider_model: 'fast_one',
  display_name: 'Fast model',
  max_class: 'internal',
  price_in_per_mtok: null,
  price_out_per_mtok: null,
  latency_p95_ms: null,
  enabled: true,
  managed_by_file: false,
}

const route = {
  id: 'r1',
  name: 'chat_default',
  primary_model_id: 'm1',
  fallback_model_id: null,
  timeout_ms: 30000,
  max_retries: 2,
  used_by: ['Support Copilot'],
  requests_24h: 0,
  enabled: true,
  managed_by_file: false,
}

const page = (data: unknown[]) => json({ data, next_cursor: null })

interface Server {
  providers?: unknown[]
  models?: unknown[]
  routes?: unknown[]
  write?: (method: string, path: string) => Response
}

/** Renders a page against a fake admin API and records what it changes. */
function start(path: string, server: Server = {}) {
  const writes: { method: string; path: string; body: unknown }[] = []
  stubFetch(async (request) => {
    const target = new URL(request.url).pathname.replace('/admin/v1', '')
    if (request.method !== 'GET') {
      const text = await request.text()
      writes.push({ method: request.method, path: target, body: text ? JSON.parse(text) : undefined })
      return server.write?.(request.method, target) ?? json({}, 500)
    }
    if (target === '/providers') return page(server.providers ?? [provider])
    if (target === '/models') return page(server.models ?? [model])
    return page(server.routes ?? [route])
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={createMemoryRouter(routes, { initialEntries: [path] })} />
    </QueryClientProvider>,
  )
  return { writes, user: userEvent.setup() }
}

describe('providers and models', () => {
  it('lists providers and models', async () => {
    start(paths.providers)
    const table = await screen.findByRole('table', { name: 'Providers' })
    expect(within(table).getByText('Not verified yet')).toBeTruthy()
    const models = await screen.findByRole('table', { name: 'Models' })
    expect(within(models).getByText('No price set')).toBeTruthy()
    expect(within(models).getByText('Up to Internal')).toBeTruthy()
  })

  it('shows who owns a model', async () => {
    start(paths.providers)
    const one = within(await screen.findByRole('table', { name: 'Models' }))
    await waitFor(() => expect(one.getByText('Support Copilot')).toBeTruthy())
  })

  it('shows a model used by several apps as shared', async () => {
    start(paths.providers, { routes: [{ ...route, used_by: ['Support Copilot', 'Claims'] }] })
    const table = within(await screen.findByRole('table', { name: 'Models' }))
    await waitFor(() => expect(table.getByText('Shared')).toBeTruthy())
  })

  it('shows empty states', async () => {
    start(paths.providers, { providers: [], models: [] })
    expect(await screen.findByText('No providers yet')).toBeTruthy()
    expect(await screen.findByText('No models yet')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Add model' })).toHaveProperty('disabled', true)
  })

  it('connects a provider and tests it', async () => {
    const { user, writes } = start(paths.providers, {
      write: (_, path) =>
        path.endsWith('/test')
          ? json({ ok: false, latency_ms: null, error: 'The provider rejected the key' })
          : json(provider, 201),
    })
    await user.click(screen.getByRole('button', { name: 'Connect provider' }))
    await user.type(screen.getByLabelText('API key'), 'sk_sample')
    await user.click(screen.getByRole('button', { name: 'Connect' }))
    expect(await screen.findByText('The provider rejected the key')).toBeTruthy()
    expect(writes[0]).toMatchObject({
      method: 'POST',
      path: '/providers',
      body: { slug: 'openai', kind: 'openai', api_key: 'sk_sample' },
    })
    expect(writes[1]?.path).toBe('/providers/p1/test')
  })

  it('marks a posture as verified', async () => {
    const { user, writes } = start(paths.providers, { write: () => json(provider) })
    await user.click(await screen.findByRole('button', { name: 'OpenAI' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Mark as verified' }))
    await waitFor(() =>
      expect(writes[0]).toEqual({ method: 'PATCH', path: '/providers/p1', body: { posture: { verified: true } } }),
    )
  })

  it('keeps providers from weir.yaml read only', async () => {
    const { user } = start(paths.providers, { providers: [{ ...provider, managed_by_file: true }] })
    await user.click(await screen.findByRole('button', { name: 'OpenAI' }))
    const dialog = screen.getByRole('dialog')
    expect(within(dialog).getByText('Set in weir.yaml')).toBeTruthy()
    expect(within(dialog).queryByRole('button', { name: 'Save changes' })).toBeNull()
    expect(within(dialog).queryByRole('button', { name: 'Delete' })).toBeNull()
    expect(within(dialog).queryByLabelText('API key')).toBeNull()
    expect(within(dialog).getByLabelText('Location').closest('fieldset[disabled]')).toBeTruthy()
  })

  it('asks an Ollama provider with a stored key for it again', async () => {
    const ollama = { ...provider, slug: 'ollama', kind: 'ollama', base_url: 'http://localhost:11434' }
    const problem = 'Enter the key again to change the address'
    const { user } = start(paths.providers, {
      providers: [ollama],
      write: () => json({ error: { code: 'validation_failed', message: 'Check the fields', fields: { api_key: problem } } }, 400),
    })
    await user.click(await screen.findByRole('button', { name: 'Ollama' }))
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByText(problem)).toBeTruthy()
    expect(screen.getByLabelText('API key').getAttribute('aria-invalid')).toBe('true')
  })

  it('shows an error of a field that is not on screen', async () => {
    const ollama = { ...provider, slug: 'ollama', kind: 'ollama', has_credentials: false }
    const { user } = start(paths.providers, {
      providers: [ollama],
      write: () =>
        json({ error: { code: 'validation_failed', message: 'Check the fields', fields: { api_key: 'Required' } } }, 400),
    })
    await user.click(await screen.findByRole('button', { name: 'Ollama' }))
    expect(screen.queryByLabelText('API key')).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect((await screen.findByRole('alert')).textContent).toBe('Required')
  })

  it('adds a model without asking for a model ID, and numbers a taken ID', async () => {
    let tries = 0
    const { user, writes } = start(paths.providers, {
      write: () => {
        tries += 1
        return tries === 1
          ? json({ error: { code: 'validation_failed', message: 'Check the fields', fields: { slug: 'Taken' } } }, 400)
          : json({ ...model, id: 'm2' }, 201)
      },
    })
    await user.click(await screen.findByRole('button', { name: 'Add model' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Add model' }))
    expect(dialog.queryByLabelText('Model ID')).toBeNull()
    await user.type(dialog.getByLabelText('Display name'), 'GPT four o')
    await user.type(dialog.getByLabelText('Model name'), 'gpt-4o')
    await user.click(dialog.getByRole('button', { name: 'Add model' }))

    await waitFor(() => expect(writes).toHaveLength(2))
    expect(writes.map((write) => (write.body as { slug: string }).slug)).toEqual(['openai-gpt-4o', 'openai-gpt-4o-2'])
  })

  it('shows why a model cannot be deleted', async () => {
    const message = 'A route uses this model. Change the route first'
    const { user, writes } = start(paths.providers, {
      write: () => json({ error: { code: 'in_use', message } }, 409),
    })
    await user.click(await screen.findByRole('button', { name: 'Fast model' }))
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    expect(writes).toHaveLength(0)
    await user.click(await screen.findByRole('button', { name: 'Delete model' }))
    expect(await within(screen.getByRole('alertdialog')).findByText(message)).toBeTruthy()
  })
})

describe('routes', () => {
  it('shows the requests of the last day', async () => {
    start(paths.routes, { routes: [{ ...route, requests_24h: 24118 }] })
    expect(await screen.findByRole('columnheader', { name: 'Requests (24h)' })).toBeTruthy()
    expect(screen.getByText('24,118')).toBeTruthy()
  })

  it('saves a new timeout', async () => {
    const { user, writes } = start(paths.routes, { write: () => json({ ...route, timeout_ms: 45000 }) })
    const input = await screen.findByLabelText('Timeout')
    await user.clear(input)
    await user.type(input, '45 s')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(writes[0]).toEqual({ method: 'PATCH', path: '/routes/r1', body: { timeout_ms: 45000, max_retries: 2 } }),
    )
    expect(screen.getByText('Support Copilot')).toBeTruthy()
  })

  it('creates a route', async () => {
    const { user, writes } = start(paths.routes, { routes: [], write: () => json(route, 201) })
    expect(await screen.findByText('No routes yet')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'New route' }))
    await user.type(screen.getByLabelText('Route name'), 'chat_fast')
    await user.click(screen.getByRole('button', { name: 'Create route' }))
    await waitFor(() =>
      expect(writes[0]?.body).toEqual({
        name: 'chat_fast',
        primary_model_id: 'm1',
        fallback_model_id: null,
        timeout_ms: 30000,
        max_retries: 2,
      }),
    )
  })

  it('closes the dialog after a delete', async () => {
    const list: unknown[] = [route, { ...route, id: 'r2', name: 'chat_other', used_by: [] }]
    const { user, writes } = start(paths.routes, {
      routes: list,
      write: () => {
        list.shift()
        return new Response(null, { status: 204 })
      },
    })
    await user.click(await screen.findByRole('button', { name: 'Edit route' }))
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    await user.click(await screen.findByRole('button', { name: 'Delete route' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: 'chat_default' })).toBeNull())
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(writes).toMatchObject([{ method: 'DELETE', path: '/routes/r1' }])
  })

  it('keeps routes from weir.yaml read only', async () => {
    start(paths.routes, { routes: [{ ...route, managed_by_file: true }] })
    expect(await screen.findByLabelText('Timeout')).toHaveProperty('disabled', true)
    expect(screen.getByRole('button', { name: 'View route' })).toBeTruthy()
  })

  it('shows a failure with a way to try again', async () => {
    stubFetch(() => json({ error: { code: 'internal_error', message: 'Internal error' } }, 500))
    render(
      <QueryClientProvider client={createQueryClient()}>
        <RouterProvider router={createMemoryRouter(routes, { initialEntries: [paths.routes] })} />
      </QueryClientProvider>,
    )
    expect(await screen.findByRole('button', { name: 'Try again' }, { timeout: 5000 })).toBeTruthy()
  })
})

describe('format', () => {
  it('reads timeouts and retries', () => {
    expect(parseTimeout('30 s')).toBe(30000)
    expect(parseTimeout('1.5')).toBe(1500)
    expect(parseTimeout('0')).toBeUndefined()
    expect(parseTimeout('4000')).toBeUndefined()
    expect(parseRetries('11')).toBeUndefined()
    expect(parseRetries('0')).toBe(0)
  })

  it('names providers', () => {
    expect(providerName({ slug: 'openai', kind: 'openai' })).toBe('OpenAI')
    expect(providerName({ slug: 'team_proxy', kind: 'openai' })).toBe('team_proxy')
  })
})
