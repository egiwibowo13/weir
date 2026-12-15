import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

// jsdom has no layout, which CodeMirror measures.
Range.prototype.getClientRects = () => ({ length: 0, item: () => null, [Symbol.iterator]: [][Symbol.iterator] }) as unknown as DOMRectList
Range.prototype.getBoundingClientRect = () => new DOMRect()

const yaml = `policy_set: default
policies:
  - name: block_secrets
    when:
      detection: [SECRET_API_KEY]
    then:
      action: block
      message: "Request contains credentials"
  - name: restricted_stays_local
    when:
      data_class: [restricted]
    then:
      action: route
      target: chat_private
`

const detail = (version: number, status: string, source: string) => ({
  version,
  status,
  note: '',
  published_by: null,
  published_at: null,
  created_at: '2026-12-02T10:00:00Z',
  source_yaml: source,
})

const detectors = [
  { detector_id: 'SECRET_API_KEY', name: 'API key or secret', pack: 'secrets', method: 'regex', data_class: 'restricted', enabled: true, hits_24h: 0, custom_id: null },
  { detector_id: 'EMAIL', name: 'Email address', pack: 'global', method: 'regex', data_class: 'confidential', enabled: true, hits_24h: 0, custom_id: null },
]

interface Server {
  set?: () => Response
  managed?: boolean
  validation?: { valid: boolean; errors: { line: number | null; message: string }[] }
}

function start({ set, managed = false, validation = { valid: true, errors: [] } }: Server = {}) {
  const writes: { method: string; path: string; body: unknown }[] = []
  stubFetch(async (request) => {
    const path = new URL(request.url).pathname.replace('/admin/v1', '')
    const page = (data: unknown[]) => json({ data, next_cursor: null })
    if (request.method !== 'GET') {
      const body: unknown = JSON.parse((await request.text()) || 'null')
      writes.push({ method: request.method, path, body })
      if (path === '/simulate')
        return json({
          data_class: 'confidential',
          detections: [{ type: 'EMAIL', count: 1 }],
          decision: 'masked',
          matched_rules: ['mask_email'],
          target_model: 'Claude Sonnet',
          transformed_text: 'Hi, email <<EMAIL_2c91a0f3>> please',
        })
      if (path.endsWith('/impact'))
        return json({ evaluated: 40, changed: 12, changes: [{ from: 'masked', to: 'blocked', count: 12 }] })
      if (path.endsWith('/validate')) return json(validation)
      if (path.endsWith('/draft')) return json(detail(4, 'draft', (body as { source_yaml: string }).source_yaml))
    }
    if (path === '/policy-sets/default') {
      return (
        set?.() ??
        json({ name: 'default', managed_by_file: managed, active: detail(3, 'active', yaml), draft: null })
      )
    }
    if (path === '/detectors') return json({ data: detectors })
    if (path === '/routes') return page([{ id: 'r1', name: 'chat_private' }])
    if (path === '/providers') return page([{ id: 'p1', slug: 'openai' }])
    if (path === '/applications') return page([{ id: 'a1', name: 'Claims Assistant' }])
    return json({ error: { code: 'not_found', message: 'Not found' } }, 404)
  })
  const router = createMemoryRouter(routes, { initialEntries: ['/policies'] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return writes
}

describe('Policies', () => {
  it('lists rules and shows the first one in the form', async () => {
    start()
    expect(await screen.findByRole('button', { name: /block_secrets/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: /restricted_stays_local/ })).toBeTruthy()
    expect(await screen.findByText('API key or secret')).toBeTruthy()
    expect((screen.getByLabelText('Message to the app') as HTMLInputElement).value).toBe('Request contains credentials')
    expect(screen.getByText(/version 3/)).toBeTruthy()
  })

  it('saves a visual edit as a draft', async () => {
    const user = userEvent.setup()
    const writes = start()
    const message = await screen.findByLabelText('Message to the app')
    await user.clear(message)
    await user.type(message, 'No secrets')
    await user.click(screen.getByRole('button', { name: 'Save draft' }))
    await waitFor(() => expect(writes.some((w) => w.path === '/policy-sets/default/draft')).toBe(true))
    const put = writes.find((w) => w.method === 'PUT')
    expect((put?.body as { source_yaml: string }).source_yaml).toMatch(/message: "?No secrets"?/)
    expect(await screen.findByText('Draft saved as version 4')).toBeTruthy()
  })

  it('adds a rule from the dialog', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add rule' }))
    await user.type(screen.getByLabelText('Rule name'), 'email_to_openai')
    await user.selectOptions(screen.getByLabelText('When data contains'), 'Email address')
    await user.selectOptions(await screen.findByLabelText('Local route'), 'chat_private')
    await user.click(screen.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByRole('button', { name: /email_to_openai/ })).toBeTruthy()
    expect(screen.getByText('Unsaved changes')).toBeTruthy()
  })

  it('does not accept a taken rule name', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add rule' }))
    await user.type(screen.getByLabelText('Rule name'), 'block_secrets')
    await user.click(screen.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByText('A rule with this name exists')).toBeTruthy()
  })

  it('shows problems from the server and blocks saving', async () => {
    const user = userEvent.setup()
    start({ validation: { valid: false, errors: [{ line: 7, message: 'unknown route' }] } })
    const message = await screen.findByLabelText('Message to the app')
    await user.type(message, 'x')
    expect(await screen.findByText(/Line 7: unknown route/)).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Save draft' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('runs a test and shows the tokenized text', async () => {
    const user = userEvent.setup()
    const writes = start()
    await screen.findByRole('option', { name: 'Claims Assistant' })
    await user.click(screen.getByRole('button', { name: 'Run test' }))
    expect(await screen.findByText('What Claude Sonnet receives')).toBeTruthy()
    expect(screen.getByText('<<EMAIL_2c91a0f3>>').tagName).toBe('MARK')
    expect(screen.getByText('mask_email')).toBeTruthy()
    const call = writes.find((w) => w.path === '/simulate')
    expect((call?.body as { application_id: string }).application_id).toBe('a1')
  })

  it('checks the impact of a saved draft', async () => {
    const user = userEvent.setup()
    start({ set: () => json({ name: 'default', managed_by_file: false, active: detail(3, 'active', yaml), draft: detail(4, 'draft', yaml) }) })
    await user.click(await screen.findByRole('button', { name: 'Check impact' }))
    expect(await screen.findByText('12 of 40 requests would get a different decision.')).toBeTruthy()
  })

  it('needs a draft to check impact', async () => {
    start()
    expect(((await screen.findByRole('button', { name: 'Check impact' })) as HTMLButtonElement).disabled).toBe(true)
  })

  it('shows the YAML editor', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'YAML' }))
    expect(await screen.findByLabelText('Policy YAML')).toBeTruthy()
  })

  it('is read only when the file manages it', async () => {
    start({ managed: true })
    expect(await screen.findByText(/Set in weir.yaml/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Save draft' })).toBeNull()
    expect((screen.getByLabelText('Message to the app') as HTMLInputElement).disabled).toBe(true)
  })

  it('shows an empty state without rules', async () => {
    start({ set: () => json({ name: 'default', managed_by_file: false, active: null, draft: null }) })
    expect(await screen.findByText('No rules yet', { selector: 'h2' })).toBeTruthy()
    expect(screen.getByText(/no published version yet/)).toBeTruthy()
  })

  it('shows an error with a retry', async () => {
    start({ set: () => json({ error: { code: 'bad_request', message: 'Boom' } }, 400) })
    expect((await screen.findByRole('alert')).textContent).toContain('Boom')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })
})
