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

const notFound = () => json({ error: { code: 'not_found', message: 'Not found' } }, 404)
const page = (data: unknown[]) => json({ data, next_cursor: null })

interface Server {
  apps?: unknown[]
  keys?: unknown[]
  usage?: () => Response
  write?: (method: string, path: string, body: unknown) => Response | Promise<Response>
}

/** Renders the page against a fake admin API and records what it changes. */
function start({ apps = [app], keys = [key], usage: usageAnswer = () => json(usage), write }: Server = {}) {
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
    if (path === '/routes') return page([{ id: 'r1', name: 'chat_default' }])
    if (path === '/providers') return page([{ id: 'prov1', slug: 'anthropic', kind: 'anthropic' }])
    if (path === '/usage') return usageAnswer()
    return notFound()
  })
  const router = createMemoryRouter(routes, { initialEntries: ['/applications'] })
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
    start()

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    expect(row.textContent).toContain('Balanced')
    expect(row.textContent).toContain('600 per minute')
    await waitFor(() => expect(row.textContent).toContain('220'))
    // 36 of the 200 requests that were not rate limited.
    expect(row.textContent).toContain('18%')
    expect(await screen.findByText('wr_live_••••3f9a')).toBeTruthy()
    expect(screen.getByText('220 requests in 24 h · never used')).toBeTruthy()
  })

  it('shows no share for an application without traffic', async () => {
    start({ usage: () => json({ ...usage, keys: [] }) })

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    await waitFor(() => expect(row.textContent).toContain('No data'))
    expect(row.textContent).not.toContain('%')
  })

  it('works without usage numbers', async () => {
    start({ usage: notFound })

    const row = (await screen.findByRole('link', { name: 'Support Copilot' })).closest('tr')!
    await waitFor(() => expect(row.textContent).toContain('Not available'))
    expect(await screen.findByText('Never used')).toBeTruthy()
  })

  it('shows an empty state', async () => {
    start({ apps: [] })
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
      provider_reused: true,
      model: { id: 'm1', slug: 'claude' },
      route: { id: 'r2', name: 'claims' },
      key: { id: 'k2', name: 'Default', kind: 'live', prefix: 'wr_live_aa', key: 'wr_live_aa_secret' },
    }
    const { writes, router, user } = start({ write: () => json(connection, 201) })
    await user.click(await screen.findByRole('button', { name: 'New application' }))
    const dialog = within(screen.getByRole('dialog', { name: 'New application' }))

    await user.click(dialog.getByRole('button', { name: 'Create application' }))
    expect(dialog.getByText('Enter a name')).toBeTruthy()
    expect(dialog.getByText('Enter a model name')).toBeTruthy()
    expect(writes).toHaveLength(0)

    await user.type(dialog.getByLabelText('Name'), 'Claims')
    await waitFor(() => expect((dialog.getByLabelText('Provider') as HTMLSelectElement).value).toBe('prov1'))
    await user.type(dialog.getByLabelText('Model name'), 'claude-sonnet')
    await user.selectOptions(dialog.getByLabelText('Privacy mode'), 'strict')
    await user.click(dialog.getByRole('button', { name: 'Create application' }))

    const shown = within(await screen.findByRole('dialog', { name: 'Your new key' }))
    expect(shown.getByText('wr_live_aa_secret')).toBeTruthy()
    expect(shown.getByText(/saved credentials were kept/)).toBeTruthy()
    expect(writes[0]).toEqual({
      method: 'POST',
      path: '/connections',
      body: { application_name: 'Claims', provider_id: 'prov1', model: 'claude-sonnet', mode: 'strict' },
    })
    await user.click(shown.getByRole('button', { name: 'Done' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/applications/app2'))
  })

  it('shows a failed connection on the dialog', async () => {
    const { user } = start({
      write: () => json({ error: { code: 'conflict', message: 'The provider could not be used' } }, 409),
    })
    await user.click(await screen.findByRole('button', { name: 'New application' }))
    const dialog = within(screen.getByRole('dialog'))
    await user.type(dialog.getByLabelText('Name'), 'Support Copilot')
    await waitFor(() => expect((dialog.getByLabelText('Provider') as HTMLSelectElement).value).toBe('prov1'))
    await user.type(dialog.getByLabelText('Model name'), 'claude')
    await user.click(dialog.getByRole('button', { name: 'Create application' }))

    expect((await dialog.findByRole('alert')).textContent).toBe('The provider could not be used')
  })

  it('sends only the changed settings', async () => {
    const { writes, user } = start({ write: () => json(app) })
    await user.click(await screen.findByRole('button', { name: 'Edit settings' }))
    const dialog = within(screen.getByRole('dialog', { name: 'Edit Support Copilot' }))
    const rpm = dialog.getByLabelText('Requests per minute')
    await user.clear(rpm)
    await user.click(dialog.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(writes).toEqual([{ method: 'PATCH', path: '/applications/app1', body: { rpm_limit: null } }])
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
})
