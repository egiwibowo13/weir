import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { publicRoutes, routes } from './routes'

const settings = {
  name: 'Acme',
  timezone: 'Asia/Jakarta',
  default_mode: 'balanced',
  detector_packs: ['global', 'secrets'],
  ner_enabled: true,
  retention_days: 365,
  managed_by_file: ['timezone'],
}

const admins = [
  { id: 'u1', email: 'egi@example.com', name: 'Egi', is_owner: true, status: 'active', admin_since: '2026-11-20T00:00:00Z', last_login_at: null, invited_at: null },
  { id: 'u2', email: 'sari@example.com', name: 'Sari', is_owner: false, status: 'active', admin_since: '2026-11-22T00:00:00Z', last_login_at: null, invited_at: null },
  { invite_id: 'i1', email: 'andi@example.com', name: null, is_owner: false, status: 'invited', admin_since: null, last_login_at: null, invited_at: '2026-12-12T00:00:00Z' },
]

interface Write { method: string; path: string; body: unknown }

function start(path: string, overrides: Record<string, Response> = {}) {
  const writes: Write[] = []
  stubFetch(async (request) => {
    const url = new URL(request.url)
    if (request.method !== 'GET') {
      writes.push({ method: request.method, path: url.pathname, body: request.body ? await request.json() : undefined })
    }
    const override = overrides[`${request.method} ${url.pathname}`]
    if (override) return override
    if (url.pathname === '/admin/v1/settings') return json(request.method === 'PATCH' ? { ...settings, name: 'Acme 2' } : settings)
    if (url.pathname === '/admin/v1/auth/me') return json({ id: 'u1', email: 'egi@example.com', name: 'Egi', is_owner: true, csrf_token: 't' })
    if (url.pathname === '/admin/v1/admins/invites')
      return json({ id: 'i2', email: 'new@example.com', expires_at: '2026-12-22T00:00:00Z', invite_url: 'http://x/invite/abc' }, 201)
    if (url.pathname === '/admin/v1/admins') return json({ data: admins, next_cursor: null })
    return new Response(null, { status: 204 })
  })
  const router = createMemoryRouter([...routes, ...publicRoutes], { initialEntries: [path] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return writes
}

describe('General settings', () => {
  it('locks fields set by the file and the secrets pack', async () => {
    start('/settings')
    expect(await screen.findByLabelText('Organization name')).toBeTruthy()
    expect((screen.getByLabelText('Time zone') as HTMLSelectElement).disabled).toBe(true)
    expect((screen.getByLabelText('Secrets') as HTMLInputElement).disabled).toBe(true)
    expect(screen.getByText('Secret detection is always on.')).toBeTruthy()
  })

  it('saves only what changed', async () => {
    const writes = start('/settings')
    const input = await screen.findByLabelText('Organization name')
    const save = screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
    expect(save.disabled).toBe(true)
    await userEvent.clear(input)
    await userEvent.type(input, 'Acme 2')
    await userEvent.click(save)
    await waitFor(() => expect(writes).toHaveLength(1))
    expect(writes[0]).toEqual({ method: 'PATCH', path: '/admin/v1/settings', body: { name: 'Acme 2' } })
  })

  it('shows an error', async () => {
    start('/settings', { 'GET /admin/v1/settings': json({ error: { code: 'forbidden', message: 'No access' } }, 403) })
    expect(await screen.findByRole('alert')).toBeTruthy()
  })
})

describe('Admins', () => {
  it('lists admins and pending invites', async () => {
    start('/settings/admins')
    expect(await screen.findByText('Invite pending')).toBeTruthy()
    expect(await screen.findByText('(you)')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Remove Sari' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Remove Egi' })).toBeNull()
  })

  it('sends an invite and shows the link once', async () => {
    const writes = start('/settings/admins')
    await userEvent.type(await screen.findByLabelText('Work email'), 'new@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send invite' }))
    expect(await screen.findByDisplayValue('http://x/invite/abc')).toBeTruthy()
    expect(writes[0]).toMatchObject({ path: '/admin/v1/admins/invites', body: { email: 'new@example.com' } })
  })

  it('checks the email before sending', async () => {
    const writes = start('/settings/admins')
    await userEvent.type(await screen.findByLabelText('Work email'), 'nope')
    await userEvent.click(screen.getByRole('button', { name: 'Send invite' }))
    expect(await screen.findByText('Enter a valid email address')).toBeTruthy()
    expect(writes).toHaveLength(0)
  })

  it('cancels an invite', async () => {
    const writes = start('/settings/admins')
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel invite for andi@example.com' }))
    await waitFor(() => expect(writes[0]).toMatchObject({ method: 'DELETE', path: '/admin/v1/admins/invites/i1' }))
  })

  it('removes an admin after confirming', async () => {
    const writes = start('/settings/admins')
    await userEvent.click(await screen.findByRole('button', { name: 'Remove Sari' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Remove admin' }))
    await waitFor(() => expect(writes[0]).toMatchObject({ method: 'DELETE', path: '/admin/v1/admins/u2' }))
  })

  it('shows an error', async () => {
    start('/settings/admins', { 'GET /admin/v1/admins': json({ error: { code: 'forbidden', message: 'No access' } }, 403) })
    expect(await screen.findByRole('alert')).toBeTruthy()
  })
})

describe('Accept invite', () => {
  it('sends the name and password with the token', async () => {
    const writes = start('/invite/tok123')
    await userEvent.type(await screen.findByLabelText('Name'), 'Andi')
    await userEvent.type(screen.getByLabelText('Password'), 'a long password 1')
    await userEvent.type(screen.getByLabelText('Confirm password'), 'a long password 1')
    await userEvent.click(screen.getByRole('button', { name: 'Join Weir' }))
    await waitFor(() => expect(writes).toHaveLength(1))
    expect(writes[0]).toMatchObject({ path: '/admin/v1/admins/invites/tok123/accept', body: { name: 'Andi' } })
  })
})
