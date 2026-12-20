import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { paths } from '../../shared/paths'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

const me = { id: 'a', email: 'a@b.co', name: 'A', is_owner: true, csrf_token: 't' }
const application = { id: 'app1', name: 'Support Copilot', mode: 'monitor' }
const connection = {
  application,
  provider: { id: 'p1', slug: 'anthropic', kind: 'anthropic' },
  provider_reused: false,
  model: { id: 'm1', slug: 'sample-model' },
  route: { id: 'r1', name: 'support-copilot' },
  key: { id: 'k1', key: 'wr_live_sample' },
}
const failure = (message: string, status: number) => json({ error: { code: 'failed', message } }, status)

type Answers = Partial<Record<string, () => Response>>

function start(answers: Answers = {}) {
  const calls: string[] = []
  const all: Answers = {
    'GET /admin/v1/setup/status': () => json({ needs_setup: true }),
    'POST /admin/v1/setup': () => json(me, 201),
    'POST /admin/v1/connections': () => json(connection, 201),
    'GET /admin/v1/events': () => json({ data: [], next_cursor: null }),
    ...answers,
  }
  const sent: Record<string, unknown> = {}
  stubFetch(async (request) => {
    const call = `${request.method} ${new URL(request.url).pathname}`
    calls.push(call)
    if (request.method === 'POST') sent[call] = await request.clone().json().catch(() => null)
    return all[call]?.() ?? failure('Not found', 404)
  })
  const router = createMemoryRouter([...routes, { path: paths.overview, element: <p>Overview page</p> }], {
    initialEntries: [paths.setup],
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { router, calls, sent }
}

async function click(name: string) {
  await userEvent.click(await screen.findByRole('button', { name }))
}

async function createAccount() {
  await userEvent.type(await screen.findByLabelText('Setup token'), 'token')
  await userEvent.type(screen.getByLabelText('Name'), 'Admin')
  await userEvent.type(screen.getByLabelText('Email'), 'a@b.co')
  await userEvent.type(screen.getByLabelText('Password'), 'correct horse battery')
  await click('Create account and continue')
}

async function connectApp() {
  await userEvent.type(await screen.findByLabelText('Application name'), application.name)
  await userEvent.type(screen.getByLabelText('Anthropic API key'), 'sample')
  await userEvent.type(screen.getByLabelText('Model name'), 'Sample-Model')
  await click('Connect and get a key')
}

describe('SetupPage', () => {
  it('leads from the account to the first request', async () => {
    let received = false
    const event = { kind: 'request', decision: 'logged_only', detections: [{ type: 'EMAIL', count: 1 }] }
    const { sent, calls } = start({
      'GET /admin/v1/events': () => json({ data: received ? [event] : [], next_cursor: null }),
    })

    await createAccount()
    await connectApp()

    const code = await screen.findByRole('region', { name: 'Sample request' })
    expect(code.textContent).toContain('api_key="wr_live_sample"')
    expect(code.textContent).toContain('model="support-copilot"')
    expect(screen.getByText('Waiting for your first request…')).toBeTruthy()
    expect(sent['POST /admin/v1/connections']).toEqual({
      application_name: 'Support Copilot',
      provider_kind: 'anthropic',
      api_key: 'sample',
      model: 'Sample-Model',
      mode: 'monitor',
    })
    expect(calls).not.toContain('POST /admin/v1/models')
    expect(calls).not.toContain('POST /admin/v1/routes')

    received = true
    expect(
      await screen.findByText(
        'First request received. Weir found 1 email address. In Monitor mode it is logged, not changed.',
        {},
        { timeout: 5000 },
      ),
    ).toBeTruthy()
  }, 15_000)

  it('keeps one message while the check for the first request keeps failing', async () => {
    let checks = 0
    start({
      'GET /admin/v1/events': () => {
        checks++
        return failure('Not found', 404)
      },
    })
    const message = 'Weir cannot check for your request right now. It keeps trying.'

    await createAccount()
    await connectApp()
    await screen.findByText(message)

    const texts = new Set<string>()
    const status = screen.getByText(message).closest('[role="status"]')!
    const observer = new MutationObserver(() => texts.add(status.textContent))
    observer.observe(status, { subtree: true, childList: true, characterData: true })
    await waitFor(() => expect(checks).toBeGreaterThan(1), { timeout: 5000 })
    observer.disconnect()

    expect([...texts]).toEqual([])
    expect(screen.getByText(message)).toBeTruthy()
  }, 15_000)

  it('moves focus to the heading of each new step', async () => {
    start()

    await screen.findByLabelText('Setup token')
    expect(document.activeElement).toBe(document.body)
    await createAccount()

    const heading = await screen.findByRole('heading', { name: 'Connect an app' })
    await waitFor(() => expect(document.activeElement).toBe(heading))
  })

  it('shows a wrong setup token and stays on the account step', async () => {
    start({ 'POST /admin/v1/setup': () => failure('Wrong setup token', 403) })

    await createAccount()

    expect((await screen.findByRole('alert')).textContent).toBe('Wrong setup token')
    expect(screen.getByRole('heading', { name: 'Create your admin account' })).toBeTruthy()
  })

  it('shows the chosen mode and lets a failed connection be retried or skipped', async () => {
    let attempts = 0
    const { calls, sent } = start({
      'POST /admin/v1/connections': () => (attempts++ === 0 ? failure('Something broke', 500) : json(connection, 201)),
    })

    await createAccount()
    expect(screen.queryByRole('link', { name: 'Skip for now' })).toBeNull()
    await userEvent.click(await screen.findByText('Advanced defaults'))
    await userEvent.click(screen.getByLabelText(/Strict/))
    await connectApp()
    expect((await screen.findByRole('alert')).textContent).toBe('Something broke')
    expect(screen.getByRole('link', { name: 'Skip for now' }).getAttribute('href')).toBe(paths.overview)

    await click('Connect and get a key')
    await screen.findByRole('region', { name: 'Sample request' })
    expect(calls.filter((call) => call === 'POST /admin/v1/connections')).toHaveLength(2)
    expect(sent['POST /admin/v1/connections']).toMatchObject({ mode: 'strict' })
  })

  it('shows the route name that the application gets', async () => {
    start()

    await createAccount()
    await userEvent.type(await screen.findByLabelText('Application name'), 'Claims Assistant')
    await userEvent.click(screen.getByText('Advanced defaults'))

    expect(screen.getByText('claims-assistant')).toBeTruthy()
  })

  it('connects an OpenAI compatible service with an address and a key', async () => {
    const { sent } = start()

    await createAccount()
    await userEvent.type(await screen.findByLabelText('Application name'), 'Support')
    await userEvent.click(screen.getByLabelText(/OpenAI compatible/))
    await userEvent.type(screen.getByLabelText('API address'), 'https://openrouter.ai/api/v1')
    await userEvent.type(screen.getByLabelText('API key'), 'sample')
    await userEvent.type(screen.getByLabelText('Model name'), 'Vendor/Some Model')
    await click('Connect and get a key')
    await screen.findByRole('region', { name: 'Sample request' })

    expect(sent['POST /admin/v1/connections']).toEqual({
      application_name: 'Support',
      provider_kind: 'openai_compatible',
      base_url: 'https://openrouter.ai/api/v1',
      api_key: 'sample',
      model: 'Vendor/Some Model',
      mode: 'monitor',
    })
  })

  it('says when an existing provider was used and the typed key was not', async () => {
    start({ 'POST /admin/v1/connections': () => json({ ...connection, provider_reused: true }, 201) })

    await createAccount()
    await connectApp()

    expect(
      await screen.findByText(
        'Weir used your existing provider anthropic. Its saved credentials were kept and the key you typed was not used.',
      ),
    ).toBeTruthy()
  })

  describe('when an admin already exists', () => {
    const page = (data: unknown[]) => () => json({ data, next_cursor: null })
    const signedIn: Answers = {
      'GET /admin/v1/setup/status': () => json({ needs_setup: false }),
      'GET /admin/v1/auth/me': () => json(me),
      'GET /admin/v1/providers': page([]),
      'GET /admin/v1/models': page([]),
      'GET /admin/v1/routes': page([]),
      'GET /admin/v1/applications': page([]),
    }
    const complete: Answers = {
      'GET /admin/v1/providers': page([{ id: 'p1', kind: 'anthropic' }]),
      'GET /admin/v1/models': page([{ id: 'm1', slug: 'sample-model', enabled: true }]),
      'GET /admin/v1/routes': page([{ id: 'r1', name: 'chat_default', enabled: true }]),
      'GET /admin/v1/applications': page([application]),
    }

    it('leaves to Overview when setup is complete', async () => {
      const { router } = start({ ...signedIn, ...complete })

      await waitFor(() => expect(router.state.location.pathname).toBe(paths.overview))
    })

    it('goes to Sign in without a session', async () => {
      const { router } = start({
        ...signedIn,
        'GET /admin/v1/auth/me': () => failure('Sign in to continue', 401),
      })

      await waitFor(() => expect(router.state.location.pathname).toBe(paths.signIn))
    })

    it('resumes at the connect step when nothing is set up', async () => {
      start(signedIn)

      expect(await screen.findByRole('heading', { name: 'Connect an app' })).toBeTruthy()
      expect(screen.queryByLabelText('Setup token')).toBeNull()
    })

    it('resumes with the provider that exists and keeps its credentials', async () => {
      const { sent } = start({ ...signedIn, ...complete, 'GET /admin/v1/applications': page([]) })

      expect(await screen.findByRole('heading', { name: 'Connect an app' })).toBeTruthy()
      expect(screen.getByText('Weir already has this provider. Its saved credentials are kept.')).toBeTruthy()
      expect(screen.queryByLabelText('Anthropic API key')).toBeNull()

      await userEvent.type(screen.getByLabelText('Application name'), application.name)
      await userEvent.type(screen.getByLabelText('Model name'), 'Sample-Model')
      await click('Connect and get a key')
      await screen.findByRole('region', { name: 'Sample request' })

      expect(sent['POST /admin/v1/connections']).toEqual({
        application_name: 'Support Copilot',
        provider_id: 'p1',
        model: 'Sample-Model',
        mode: 'monitor',
      })
    })
  })
})
