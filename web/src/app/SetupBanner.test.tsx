import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { createQueryClient } from '../shared/api'
import { paths } from '../shared/paths'
import { json, stubFetch } from '../test/fetch'
import { SetupBanner } from './SetupBanner'

const page = (data: unknown[]) => json({ data, next_cursor: null })

function start(answers: Record<string, unknown[]>) {
  const calls: string[] = []
  stubFetch((request) => {
    const path = new URL(request.url).pathname
    calls.push(path)
    return page(answers[path] ?? [])
  })
  render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter>
        <SetupBanner />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return calls
}

describe('SetupBanner', () => {
  it('offers to finish setup when there is no provider', async () => {
    start({})

    const link = await screen.findByRole('link', { name: 'Connect an app' })
    expect(link.getAttribute('href')).toBe(paths.setup)
  })

  it('offers it when an application is missing', async () => {
    start({
      '/admin/v1/providers': [{ id: 'p1' }],
      '/admin/v1/models': [{ id: 'm1', enabled: true }],
      '/admin/v1/routes': [{ id: 'r1', enabled: true }],
    })

    expect(await screen.findByRole('link', { name: 'Connect an app' })).toBeTruthy()
  })

  it('hides when setup is complete', async () => {
    const calls = start({
      '/admin/v1/providers': [{ id: 'p1' }],
      '/admin/v1/models': [{ id: 'm1', enabled: true }],
      '/admin/v1/routes': [{ id: 'r1', enabled: true }],
      '/admin/v1/applications': [{ id: 'a1' }],
    })

    await waitFor(() => expect(calls).toContain('/admin/v1/applications'))
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Connect an app' })).toBeNull())
    expect(screen.queryByRole('region', { name: 'Setup' })).toBeNull()
  })
})
