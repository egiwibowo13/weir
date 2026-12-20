import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { choose } from '../../test/select'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../../shared/api'
import { json, stubFetch } from '../../test/fetch'
import { pieces, wordsOf } from './components/AddCustomPattern'
import { routes } from './routes'

const base = { enabled: true, hits_24h: 0 }
const detectors = [
  { ...base, detector_id: 'ID_NIK', name: 'NIK', pack: 'indonesia', method: 'Pattern', data_class: 'confidential', custom_id: null },
  {
    ...base,
    detector_id: 'CUSTOM_MEMBER',
    name: 'Member number',
    pack: 'custom',
    method: 'Your pattern',
    data_class: 'confidential',
    custom_id: '0b9f2d9e-6a0b-4b53-9d4e-6f2b0c1d2e3f',
  },
]

interface Call {
  method: string
  path: string
  body: unknown
}

function start(handler?: (call: Call) => Response | undefined) {
  const calls: Call[] = []
  stubFetch(async (request) => {
    const path = new URL(request.url).pathname
    const body = request.method === 'GET' || request.method === 'DELETE' ? undefined : await request.json()
    const call = { method: request.method, path, body }
    calls.push(call)
    const custom = handler?.(call)
    if (custom) return custom
    if (path.endsWith('/custom/test')) {
      const sample = (body as { sample: string }).sample
      const at = sample.indexOf('MBR')
      return json({ matches: at < 0 ? [] : [{ start: at, end: at + 11 }] })
    }
    if (request.method === 'POST') return json(detectors[1], 201)
    if (request.method === 'DELETE') return new Response(null, { status: 204 })
    return json({ data: detectors })
  })
  const router = createMemoryRouter(routes, { initialEntries: ['/detectors'] })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return calls
}

async function openDialog() {
  await userEvent.click(await screen.findByRole('button', { name: 'Add custom detector' }))
}

describe('pieces', () => {
  it('cuts the sample at byte offsets', () => {
    expect(pieces('é MBR1 x', [{ start: 3, end: 7 }])).toEqual([
      { text: 'é ', hit: false },
      { text: 'MBR1', hit: true },
      { text: ' x', hit: false },
    ])
  })

  it('ignores matches outside the text', () => {
    expect(pieces('abc', [{ start: 2, end: 9 }])).toEqual([{ text: 'abc', hit: false }])
  })
})

describe('Add custom detector', () => {
  it('tries the pattern on the test text as you type', async () => {
    const calls = start()
    await openDialog()
    await userEvent.type(await screen.findByLabelText('Pattern'), 'MBR\\d+')
    await userEvent.type(screen.getByLabelText('Test text'), 'Please check member MBR20481937 now')
    expect(await screen.findByText('MBR20481937', { selector: 'mark' })).toBeTruthy()
    expect(screen.getByText(/1 match/)).toBeTruthy()
    const test = calls.filter((call) => call.path === '/admin/v1/detectors/custom/test').at(-1)
    expect(test?.body).toEqual({ pattern: 'MBR\\d+', sample: 'Please check member MBR20481937 now' })
    expect(calls.some((call) => call.method === 'POST' && call.path === '/admin/v1/detectors/custom')).toBe(false)
  })

  it('shows what is wrong with the pattern', async () => {
    start((call) =>
      call.path.endsWith('/custom/test')
        ? json({ error: { code: 'validation_failed', message: 'Check the fields', fields: { pattern: 'This is not a valid RE2 pattern' } } }, 400)
        : undefined,
    )
    await openDialog()
    await userEvent.type(await screen.findByLabelText('Pattern'), '(a')
    await userEvent.type(screen.getByLabelText('Test text'), 'a')
    expect(await screen.findByText('This is not a valid RE2 pattern')).toBeTruthy()
  })

  it('needs a name and a pattern', async () => {
    const calls = start()
    await openDialog()
    await userEvent.click(await screen.findByRole('button', { name: 'Save detector' }))
    expect(screen.getByText('Enter a name')).toBeTruthy()
    expect(screen.getByText('Enter a pattern')).toBeTruthy()
    expect(calls.some((call) => call.method === 'POST')).toBe(false)
  })

  it('saves the pattern and closes the dialog', async () => {
    const calls = start()
    await openDialog()
    const name = await screen.findByLabelText('Name')
    await userEvent.type(name, 'Member number')
    await userEvent.type(screen.getByLabelText('Pattern'), 'MBR\\d+')
    await choose(userEvent, screen.getByLabelText('Data class'), 'Restricted')
    await userEvent.click(screen.getByRole('button', { name: 'Save detector' }))
    await waitFor(() => expect(screen.queryByLabelText('Name')).toBeNull())
    const saved = calls.find((call) => call.method === 'POST' && call.path === '/admin/v1/detectors/custom')
    expect(saved?.body).toEqual({ name: 'Member number', kind: 'pattern', pattern: 'MBR\\d+', data_class: 'restricted' })
  })

  it('shows a conflict from the server', async () => {
    start((call) =>
      call.method === 'POST' && !call.path.endsWith('/test')
        ? json({ error: { code: 'detector_exists', message: 'A detector with this name already exists' } }, 409)
        : undefined,
    )
    await openDialog()
    await userEvent.type(await screen.findByLabelText('Name'), 'Member number')
    await userEvent.type(screen.getByLabelText('Pattern'), 'X')
    await userEvent.click(screen.getByRole('button', { name: 'Save detector' }))
    expect((await screen.findByRole('alert')).textContent).toBe('A detector with this name already exists')
  })

  it('removes a custom detector, and only a custom one', async () => {
    const calls = start()
    expect(await screen.findByRole('rowheader', { name: /^NIK/ })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Remove NIK' })).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Remove Member number' }))
    expect(calls.some((call) => call.method === 'DELETE')).toBe(false)
    await userEvent.click(await screen.findByRole('button', { name: 'Remove detector' }))
    await waitFor(() =>
      expect(calls.some((call) => call.method === 'DELETE' && call.path === '/admin/v1/detectors/custom/0b9f2d9e-6a0b-4b53-9d4e-6f2b0c1d2e3f')).toBe(true),
    )
  })

  it('fills the form from an example', async () => {
    start()
    await openDialog()
    await userEvent.click(await screen.findByRole('button', { name: 'Member number' }))
    expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Member number')
    expect((screen.getByLabelText('Pattern') as HTMLTextAreaElement).value).toBe('\\bMBR\\d{10}\\b')
    expect((screen.getByLabelText('Test text') as HTMLTextAreaElement).value).toContain('MBR2024018233')
  })

  it('saves a word list, one word per line', async () => {
    const calls = start((call) => (call.path.endsWith('/custom/test') ? json({ matches: [] }) : undefined))
    await openDialog()
    await userEvent.click(await screen.findByRole('button', { name: 'Word list' }))
    await userEvent.type(screen.getByLabelText('Name'), 'Project names')
    await userEvent.type(screen.getByLabelText('Words'), 'Project Atlas{enter}{enter}  Project Orion  ')
    await userEvent.click(screen.getByRole('button', { name: 'Save detector' }))
    await waitFor(() => expect(calls.some((call) => call.method === 'POST' && call.path === '/admin/v1/detectors/custom')).toBe(true))
    const saved = calls.find((call) => call.method === 'POST' && call.path === '/admin/v1/detectors/custom')
    expect(saved?.body).toEqual({ name: 'Project names', kind: 'dictionary', words: ['Project Atlas', 'Project Orion'], data_class: 'confidential' })
  })

  it('needs at least one word', async () => {
    start()
    await openDialog()
    await userEvent.click(await screen.findByRole('button', { name: 'Word list' }))
    await userEvent.type(screen.getByLabelText('Name'), 'Terms')
    await userEvent.click(screen.getByRole('button', { name: 'Save detector' }))
    expect(screen.getByText('Enter at least one word')).toBeTruthy()
  })
})

describe('wordsOf', () => {
  it('trims lines and drops empty ones', () => {
    expect(wordsOf(' a \n\n b\n  ')).toEqual(['a', 'b'])
  })
})
