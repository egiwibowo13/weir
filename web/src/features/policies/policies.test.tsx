import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import { choose } from '../../test/select'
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
  at?: string
  validation?: { valid: boolean; errors: { line: number | null; message: string }[] }
}

function start({ set, managed = false, validation = { valid: true, errors: [] }, at = '/policies' }: Server = {}) {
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
      if (path === '/policy-sets/default/publish') return json(detail(4, 'active', yaml))
      if (path === '/policy-sets/default/rollback') return json(detail(5, 'active', yaml))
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
    if (path === '/policy-sets/default/versions')
      return page([
        { ...detail(3, 'active', ''), source_yaml: undefined, note: 'Keep it local', published_by: 'u1', published_at: '2026-12-13T10:55:00Z' },
        { ...detail(2, 'replaced', ''), source_yaml: undefined, note: 'Older', published_by: null, published_at: '2026-12-02T10:00:00Z' },
        { ...detail(4, 'draft', ''), source_yaml: undefined },
      ])
    if (path === '/policy-sets/default/versions/3') return json(detail(3, 'active', yaml + '  - name: extra\n'))
    if (path === '/policy-sets/default/versions/2') return json(detail(2, 'replaced', yaml))
    if (path === '/detectors') return json({ data: detectors })
    if (path === '/routes') return page([{ id: 'r1', name: 'chat_private' }])
    if (path === '/providers') return page([{ id: 'p1', slug: 'openai' }])
    if (path === '/applications') return page([{ id: 'a1', name: 'Claims Assistant' }])
    return json({ error: { code: 'not_found', message: 'Not found' } }, 404)
  })
  const router = createMemoryRouter(routes, { initialEntries: [at] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return writes
}

describe('Policies', () => {
  it('lists the policies and opens one in a window', async () => {
    const user = userEvent.setup()
    start()
    expect(await screen.findByRole('button', { name: /^block_secrets/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: /^restricted_stays_local/ })).toBeTruthy()
    expect(screen.getByText('version 3')).toBeTruthy()
    expect(screen.queryByLabelText('Message to the app')).toBeNull()
    await user.click(screen.getByRole('button', { name: /^block_secrets/ }))
    expect(((await screen.findByLabelText('Message to the app')) as HTMLInputElement).value).toBe('Request contains credentials')
    expect(screen.getByRole('dialog')).toBeTruthy()
  })

  it('has one list and no side panels', async () => {
    start()
    await screen.findByRole('button', { name: /^block_secrets/ })
    expect(screen.queryByText('Impact of the draft')).toBeNull()
    expect(screen.queryByText('Try it')).toBeNull()
    expect(screen.getByRole('button', { name: 'Test policies' })).toBeTruthy()
  })

  it('saves a visual edit as a draft by itself', async () => {
    const user = userEvent.setup()
    const writes = start()
    await user.click(await screen.findByRole('button', { name: /^block_secrets/ }))
    const message = await screen.findByLabelText('Message to the app')
    await user.clear(message)
    await user.type(message, 'No secrets')
    await user.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByRole('button', { name: 'Save draft' })).toBeNull()
    await waitFor(() => expect(writes.some((w) => w.method === 'PUT')).toBe(true), { timeout: 3000 })
    const put = writes.find((w) => w.method === 'PUT')
    expect((put?.body as { source_yaml: string }).source_yaml).toMatch(/message: "?No secrets"?/)
    expect(await screen.findByText('Changes saved as a draft. They are not live yet.')).toBeTruthy()
  })

  it('adds a rule from the dialog', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add policy' }))
    await user.type(screen.getByLabelText('Policy name'), 'email_to_openai')
    await choose(user, screen.getByLabelText('When data contains'), 'Email address')
    const dialog = within(screen.getByRole('dialog'))
    await choose(user, dialog.getByLabelText('Then'), 'Keep it on a local model')
    await choose(user, await dialog.findByLabelText('Local route'), 'chat_private')
    await user.click(screen.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByRole('button', { name: /^email_to_openai/ })).toBeTruthy()
    expect(screen.getByText('Saving your changes')).toBeTruthy()
  })

  it('starts a rule from an example', async () => {
    const user = userEvent.setup()
    const writes = start()
    await user.click(await screen.findByRole('button', { name: 'Add policy' }))
    await user.click(await screen.findByRole('button', { name: 'Mask phone numbers' }))
    expect((screen.getByLabelText('Policy name') as HTMLInputElement).value).toBe('mask_phone_numbers')
    await user.click(screen.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByRole('button', { name: /^mask_phone_numbers/ })).toBeTruthy()
    expect(writes.some((write) => write.method === 'PUT')).toBe(false)
  })

  it('gives an example a free name', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add policy' }))
    await user.click(await screen.findByRole('button', { name: 'Keep restricted data local' }))
    expect((screen.getByLabelText('Policy name') as HTMLInputElement).value).toBe('restricted_stays_local_2')
  })

  it('shows which applications a policy is for', async () => {
    start()
    expect((await screen.findAllByText('For: All applications')).length).toBe(2)
  })

  it('maps a policy to several applications', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add policy' }))
    const dialog = within(screen.getByRole('dialog'))
    await user.type(dialog.getByLabelText('Policy name'), 'claims_only')
    await choose(user, dialog.getByLabelText('Add application'), 'Claims Assistant')
    expect(dialog.getByText(/from Claims Assistant/)).toBeTruthy()
    await user.click(dialog.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByText('For: Claims Assistant')).toBeTruthy()
  })

  it('removes a rule from the draft', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: /^restricted_stays_local/ }))
    await user.click(await screen.findByRole('button', { name: 'Remove policy' }))
    await user.click(await screen.findByRole('button', { name: 'Remove policy' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: /^restricted_stays_local/ })).toBeNull())
    expect(screen.getByRole('button', { name: /^block_secrets/ })).toBeTruthy()
    expect(screen.getByText('Saving your changes')).toBeTruthy()
  })

  it('removes a policy from its row, after a question', async () => {
    const user = userEvent.setup()
    const writes = start()
    await user.click(await screen.findByRole('button', { name: 'Remove restricted_stays_local' }))
    expect(await screen.findByText('Remove restricted_stays_local?')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Remove policy' }))
    await waitFor(() => expect(screen.queryByRole('button', { name: /^restricted_stays_local/ })).toBeNull())
    expect(screen.getByRole('button', { name: /^block_secrets/ })).toBeTruthy()
    await waitFor(() => expect(writes.some((w) => w.method === 'PUT')).toBe(true), { timeout: 3000 })
    expect((writes.find((w) => w.method === 'PUT')?.body as { source_yaml: string }).source_yaml).not.toContain('restricted_stays_local')
  })

  it('keeps a policy when the question is cancelled', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Remove block_secrets' }))
    await user.click(await screen.findByRole('button', { name: 'Cancel' }))
    expect(screen.getByRole('button', { name: /^block_secrets/ })).toBeTruthy()
  })

  it('shows the live version, which cannot be changed', async () => {
    const user = userEvent.setup()
    start({ set: () => json({ name: 'default', managed_by_file: false, active: detail(3, 'active', yaml), draft: detail(4, 'draft', yaml.replace('block_secrets', 'draft_only')) }) })
    expect(await screen.findByRole('button', { name: /^draft_only/ })).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Live, version 3' }))
    expect(await screen.findByRole('button', { name: /^block_secrets/ })).toBeTruthy()
    expect(screen.queryByRole('button', { name: /^draft_only/ })).toBeNull()
    expect(screen.getByText(/You can look but not change it/)).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Add policy' }) as HTMLButtonElement).disabled).toBe(true)
    expect(screen.queryByRole('button', { name: 'Remove block_secrets' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Draft' }))
    expect(await screen.findByRole('button', { name: /^draft_only/ })).toBeTruthy()
  })

  it('shows the live tab even when nothing is live yet', async () => {
    const user = userEvent.setup()
    start({ set: () => json({ name: 'default', managed_by_file: false, active: null, draft: null }) })
    await user.click(await screen.findByRole('button', { name: 'Live' }))
    expect(await screen.findByText(/Nothing is live yet/)).toBeTruthy()
    expect(screen.getByText('No live policies')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Draft' }))
    expect(screen.queryByText('No live policies')).toBeNull()
  })

  it('shows the live version as YAML', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Live, version 3' }))
    await user.click(screen.getByRole('button', { name: 'YAML' }))
    expect(await screen.findByLabelText('Policy YAML')).toBeTruthy()
  })

  it('has one button to publish and none to save', async () => {
    start({ set: () => json({ name: 'default', managed_by_file: false, active: detail(3, 'active', yaml), draft: detail(4, 'draft', yaml.replace('Request contains', 'Found')) }) })
    expect(await screen.findByRole('button', { name: 'Publish' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Save draft' })).toBeNull()
    expect(await screen.findByText('Changes saved as a draft. They are not live yet.')).toBeTruthy()
  })

  it('says what a policy about detections covers', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: /^block_secrets/ }))
    expect(await screen.findByText('This applies to the whole request, not only the listed detections.')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Add policy' }))
    const dialog = within(await screen.findByRole('dialog'))
    await choose(user, dialog.getByLabelText('When data contains'), 'Email address')
    await choose(user, dialog.getByLabelText('Then'), 'Mask, permanent')
    expect(await dialog.findByText('Only the listed detections are changed. Other data in the request follows the mode.')).toBeTruthy()
  })

  it('explains what the modes do without rules', async () => {
    start()
    expect(await screen.findByText('What happens without policies')).toBeTruthy()
    expect(screen.getByRole('table', { name: /What each mode does/ })).toBeTruthy()
  })

  it('describes each rule in a sentence', async () => {
    start()
    expect(await screen.findByText('If a request has API key or secret')).toBeTruthy()
    expect(screen.getByText('If a request is restricted data')).toBeTruthy()
  })

  it('shows the message field only for a block rule', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: /^block_secrets/ }))
    expect(await screen.findByLabelText('Message to the app')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: /^restricted_stays_local/ }))
    await screen.findByRole('dialog')
    expect(screen.queryByLabelText('Message to the app')).toBeNull()
  })

  it('does not accept a taken rule name', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'Add policy' }))
    await user.type(screen.getByLabelText('Policy name'), 'block_secrets')
    await user.click(screen.getByRole('button', { name: 'Add to draft' }))
    expect(await screen.findByText('A policy with this name exists')).toBeTruthy()
  })

  it('shows problems from the server and does not save', async () => {
    const user = userEvent.setup()
    const writes = start({ validation: { valid: false, errors: [{ line: 7, message: 'unknown route' }] } })
    await user.click(await screen.findByRole('button', { name: /^block_secrets/ }))
    await user.type(await screen.findByLabelText('Message to the app'), 'x')
    expect((await screen.findAllByText(/Line 7: unknown route/)).length).toBeGreaterThan(0)
    await user.click(screen.getByRole('button', { name: 'Done' }))
    expect(await screen.findByText(/Fix the problems below/)).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Publish' }) as HTMLButtonElement).disabled).toBe(true)
    await new Promise((resolve) => setTimeout(resolve, 1200))
    expect(writes.some((w) => w.method === 'PUT')).toBe(false)
  })

  it('runs a test and shows the tokenized text', async () => {
    const user = userEvent.setup()
    const writes = start()
    await user.click(await screen.findByRole('button', { name: 'Test policies' }))
    const asApp = await screen.findByRole('combobox', { name: 'As app' })
    await waitFor(() => expect(asApp.textContent).toBe('Claims Assistant'))
    await user.click(screen.getByRole('button', { name: 'Run test' }))
    expect(await screen.findByText('What Claude Sonnet receives')).toBeTruthy()
    expect(screen.getByText('<<EMAIL_2c91a0f3>>').tagName).toBe('MARK')
    expect(screen.getByText('mask_email')).toBeTruthy()
    const call = writes.find((w) => w.path === '/simulate')
    expect((call?.body as { application_id: string }).application_id).toBe('a1')
  })

  it('shows the YAML editor', async () => {
    const user = userEvent.setup()
    start()
    await user.click(await screen.findByRole('button', { name: 'YAML' }))
    expect(await screen.findByLabelText('Policy YAML')).toBeTruthy()
  })

  it('is read only when the file manages it', async () => {
    start({ managed: true })
    const user = userEvent.setup()
    expect(await screen.findByText(/Set in weir.yaml/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Save draft' })).toBeNull()
    expect((screen.getByRole('button', { name: 'Add policy' }) as HTMLButtonElement).disabled).toBe(true)
    await user.click(screen.getByRole('button', { name: /^block_secrets/ }))
    expect(((await screen.findByLabelText('Message to the app')) as HTMLInputElement).disabled).toBe(true)
  })

  it('shows an empty state without rules', async () => {
    start({ set: () => json({ name: 'default', managed_by_file: false, active: null, draft: null }) })
    expect(await screen.findByText('No policies yet', { selector: 'h2' })).toBeTruthy()
    expect(screen.getByText('Nothing is published yet')).toBeTruthy()
  })

  it('shows an error with a retry', async () => {
    start({ set: () => json({ error: { code: 'bad_request', message: 'Boom' } }, 400) })
    expect((await screen.findByRole('alert')).textContent).toContain('Boom')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  })

  it('publishes the draft with a note', async () => {
    const user = userEvent.setup()
    const writes = start({ set: () => json({ name: 'default', managed_by_file: false, active: detail(3, 'active', yaml), draft: detail(4, 'draft', yaml.replace('Request contains', 'Found')) }) })
    await user.click(await screen.findByRole('button', { name: 'Publish' }))
    expect(await screen.findByText('12 of 40 requests would get a different decision.')).toBeTruthy()
    await user.type(screen.getByLabelText('Note for this version'), 'Go live')
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Publish' }))
    expect(await screen.findByText('Version 4 is now live for all applications')).toBeTruthy()
    const call = writes.find((w) => w.path === '/policy-sets/default/publish')
    expect(call?.body).toEqual({ note: 'Go live' })
  })

  it('needs a saved draft to publish', async () => {
    start()
    expect(((await screen.findByRole('button', { name: 'Publish' })) as HTMLButtonElement).disabled).toBe(true)
  })
})

describe('Version history', () => {
  it('lists published versions and shows the changes', async () => {
    start({ at: '/policies/versions' })
    expect(await screen.findByRole('button', { name: 'Version 3' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Version 4' })).toBeNull()
    expect(screen.getByText('weir.yaml')).toBeTruthy()
    const changes = await screen.findByLabelText('Changes')
    await waitFor(() => expect(changes.textContent).toContain('+   - name: extra'))
  })

  it('rolls back after a confirmation', async () => {
    const user = userEvent.setup()
    const writes = start({ at: '/policies/versions' })
    await user.click(await screen.findByRole('button', { name: 'Roll back' }))
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Roll back' }))
    expect(await screen.findByText('Version 5 is now active for all applications.')).toBeTruthy()
    expect(writes.find((w) => w.path === '/policy-sets/default/rollback')?.body).toEqual({ version: 2 })
  })
})
