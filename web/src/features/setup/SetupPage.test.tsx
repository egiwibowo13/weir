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
const failure = (message: string, status: number) => json({ error: { code: 'failed', message } }, status)

type Answers = Partial<Record<string, () => Response>>

function start(answers: Answers = {}) {
  const calls: string[] = []
  const all: Answers = {
    'GET /admin/v1/setup/status': () => json({ needs_setup: true }),
    'POST /admin/v1/setup': () => json(me, 201),
    'POST /admin/v1/providers': () => json({ id: 'p1', kind: 'anthropic' }, 201),
    'POST /admin/v1/applications': () => json(application, 201),
    'POST /admin/v1/applications/app1/keys': () => json({ key: 'wr_test_sample' }, 201),
    'PATCH /admin/v1/applications/app1': () => json(application),
    'GET /admin/v1/models': () => json({ data: [], next_cursor: null }),
    'POST /admin/v1/models': () => json({ id: 'm1', slug: 'sample-model' }, 201),
    'POST /admin/v1/routes': () => json({ id: 'r1', name: 'chat_default' }, 201),
    'GET /admin/v1/routes': () => json({ data: [{ name: 'fast_route', enabled: true }], next_cursor: null }),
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

async function connectProvider() {
  await userEvent.type(await screen.findByLabelText('Anthropic API key'), 'sample')
  await userEvent.type(screen.getByLabelText('Model name'), 'Sample-Model')
  await click('Connect and continue')
}

async function createApplication() {
  await userEvent.type(await screen.findByLabelText('Application name'), application.name)
  await click('Create and get a key')
}

describe('SetupPage', () => {
  it('leads from the account to the first request', async () => {
    let received = false
    const event = { kind: 'request', decision: 'logged_only', detections: [{ type: 'EMAIL', count: 1 }] }
    start({ 'GET /admin/v1/events': () => json({ data: received ? [event] : [], next_cursor: null }) })

    await createAccount()
    await connectProvider()
    await createApplication()

    const code = await screen.findByRole('region', { name: 'Sample request' })
    expect(code.textContent).toContain('api_key="wr_test_sample"')
    expect(code.textContent).toContain('model="fast_route"')
    expect(screen.getByText('Waiting for your first request…')).toBeTruthy()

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
    await connectProvider()
    await createApplication()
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

    const heading = await screen.findByRole('heading', { name: 'Connect your first model provider' })
    await waitFor(() => expect(document.activeElement).toBe(heading))
  })

  it('shows a wrong setup token and stays on the account step', async () => {
    start({ 'POST /admin/v1/setup': () => failure('Wrong setup token', 403) })

    await createAccount()

    expect((await screen.findByRole('alert')).textContent).toBe('Wrong setup token')
    expect(screen.getByRole('heading', { name: 'Create your admin account' })).toBeTruthy()
  })

  it('lets a failed provider connection be skipped', async () => {
    start({ 'POST /admin/v1/providers': () => failure('This provider already exists', 409) })

    await createAccount()
    expect(screen.queryByRole('button', { name: 'Skip for now' })).toBeNull()
    await connectProvider()
    await click('Skip for now')

    expect(await screen.findByRole('heading', { name: 'Create your first application' })).toBeTruthy()
  })

  it('does not create the application again after a failed key or a step back', async () => {
    let attempts = 0
    const { calls } = start({
      'POST /admin/v1/applications/app1/keys': () =>
        attempts++ === 0 ? failure('Something broke', 500) : json({ key: 'wr_test_sample' }, 201),
    })

    await createAccount()
    await connectProvider()
    await createApplication()
    await screen.findByRole('alert')
    await click('Create and get a key')
    await click('Back')
    await click('Create and get a key')

    await screen.findByRole('region', { name: 'Sample request' })
    expect(calls.filter((call) => call === 'POST /admin/v1/applications')).toHaveLength(1)
    expect(calls.filter((call) => call === 'POST /admin/v1/applications/app1/keys')).toHaveLength(2)
  })

  it('creates the model and the default route after the provider', async () => {
    const { sent } = start()

    await createAccount()
    await connectProvider()
    await screen.findByRole('heading', { name: 'Create your first application' })

    expect(sent['POST /admin/v1/models']).toEqual({
      slug: 'sample-model',
      provider_id: 'p1',
      provider_model: 'Sample-Model',
      display_name: 'Sample-Model',
      max_class: 'internal',
    })
    expect(sent['POST /admin/v1/routes']).toEqual({ name: 'chat_default', primary_model_id: 'm1' })
  })

  it('connects an OpenAI compatible service with an address and a key', async () => {
    const { sent } = start()

    await createAccount()
    await userEvent.click(await screen.findByLabelText(/OpenAI compatible/))
    await userEvent.type(screen.getByLabelText('API address'), 'https://openrouter.ai/api/v1')
    await userEvent.type(screen.getByLabelText('API key'), 'sample')
    await userEvent.type(screen.getByLabelText('Model name'), 'Vendor/Some Model')
    await click('Connect and continue')
    await screen.findByRole('heading', { name: 'Create your first application' })

    expect(sent['POST /admin/v1/providers']).toEqual({
      slug: 'openai_compatible',
      kind: 'openai_compatible',
      base_url: 'https://openrouter.ai/api/v1',
      api_key: 'sample',
    })
    expect(sent['POST /admin/v1/models']).toMatchObject({
      slug: 'vendor-some-model',
      provider_model: 'Vendor/Some Model',
    })
  })

  it('lets an OpenAI compatible service work without a key', async () => {
    const { sent } = start()

    await createAccount()
    await userEvent.click(await screen.findByLabelText(/OpenAI compatible/))
    await userEvent.type(screen.getByLabelText('API address'), 'http://localhost:8000/v1')
    await userEvent.type(screen.getByLabelText('Model name'), 'local-model')
    await click('Connect and continue')
    await screen.findByRole('heading', { name: 'Create your first application' })

    expect(sent['POST /admin/v1/providers']).toEqual({
      slug: 'openai_compatible',
      kind: 'openai_compatible',
      base_url: 'http://localhost:8000/v1',
    })
  })

  it('keeps an existing model and default route', async () => {
    const { calls } = start({
      'GET /admin/v1/models': () => json({ data: [{ id: 'm9', slug: 'sample-model' }], next_cursor: null }),
      'GET /admin/v1/routes': () => json({ data: [{ name: 'chat_default', enabled: true }], next_cursor: null }),
    })

    await createAccount()
    await connectProvider()
    await screen.findByRole('heading', { name: 'Create your first application' })

    expect(calls).not.toContain('POST /admin/v1/models')
    expect(calls).not.toContain('POST /admin/v1/routes')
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

    it('resumes at the provider step when nothing is set up', async () => {
      start(signedIn)

      expect(await screen.findByRole('heading', { name: 'Connect your first model provider' })).toBeTruthy()
      expect(screen.queryByLabelText('Setup token')).toBeNull()
    })

    it('resumes at the application step when a provider is ready', async () => {
      start({ ...signedIn, ...complete, 'GET /admin/v1/applications': page([]) })

      expect(await screen.findByRole('heading', { name: 'Create your first application' })).toBeTruthy()
    })
  })
})
