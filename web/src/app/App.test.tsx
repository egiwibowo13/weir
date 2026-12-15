import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { api, createQueryClient, sessionQueryKey, unwrap } from '../shared/api'
import { paths } from '../shared/paths'
import { json, stubFetch } from '../test/fetch'
import { App } from './App'
import { connectSession } from './connectSession'
import { routeTree } from './router'

const me = { id: 'a', email: 'a@b.co', name: 'A', is_owner: true, csrf_token: 't' }

function start(path: string, session: () => Response) {
  stubFetch((request) => (request.url.endsWith('/auth/me') ? session() : json({ needs_setup: false })))
  const queryClient = createQueryClient()
  const router = createMemoryRouter(routeTree, { initialEntries: [path] })
  connectSession(router, queryClient)
  render(<App queryClient={queryClient} router={router} />)
  return { router, queryClient }
}

describe('App', () => {
  it('shows the sidebar with every page and marks the current one', async () => {
    start(paths.policies, () => json(me))

    const nav = await screen.findByRole('navigation', { name: 'Main' })
    expect(within(nav).getAllByRole('link').map((link) => link.textContent)).toEqual([
      'Overview',
      'Applications',
      'Providers and Models',
      'Routes',
      'Policies',
      'Detectors',
      'Activity',
      'Usage',
      'Settings',
    ])
    expect(within(nav).getByRole('link', { name: 'Policies' }).getAttribute('aria-current')).toBe('page')
    expect(within(nav).getByRole('link', { name: 'Overview' }).getAttribute('aria-current')).toBeNull()
    expect(await within(nav).findByText('Gateway healthy')).toBeTruthy()
  })

  it('signs out from the sidebar and forgets the cached data', async () => {
    let signedIn = true
    stubFetch((request) => {
      if (request.url.endsWith('/auth/me')) {
        return signedIn ? json(me) : json({ error: { code: 'unauthorized', message: 'Sign in to continue' } }, 401)
      }
      if (request.url.endsWith('/auth/logout')) {
        signedIn = false
        return new Response(null, { status: 204 })
      }
      return json({ needs_setup: false })
    })
    const queryClient = createQueryClient()
    const router = createMemoryRouter(routeTree, { initialEntries: [paths.usage] })
    connectSession(router, queryClient)
    render(<App queryClient={queryClient} router={router} />)

    await userEvent.click(await screen.findByRole('button', { name: 'Sign out' }))

    await waitFor(() => expect(router.state.location.pathname).toBe(paths.signIn))
    expect(signedIn).toBe(false)
    await waitFor(() => expect(queryClient.getQueryData(sessionQueryKey)).toBeUndefined())
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeTruthy()
  })

  it('goes to Sign in without a session', async () => {
    const { router } = start(paths.usage, () => json({ error: { code: 'unauthorized', message: 'Sign in to continue' } }, 401))

    await waitFor(() => expect(router.state.location.pathname).toBe(paths.signIn))
    expect(screen.queryByRole('navigation', { name: 'Main' })).toBeNull()
  })

  it('stays on a public page when the session is missing', async () => {
    const { router, queryClient } = start(paths.signIn, () =>
      json({ error: { code: 'unauthorized', message: 'Sign in to continue' } }, 401),
    )
    const navigate = vi.spyOn(router, 'navigate')

    await expect(
      queryClient.fetchQuery({ queryKey: sessionQueryKey, queryFn: () => unwrap(api.GET('/admin/v1/auth/me')) }),
    ).rejects.toThrow('Sign in to continue')
    expect(navigate).not.toHaveBeenCalled()
  })

  it('keeps the page when the session cannot be fetched again', async () => {
    let failing = false
    const { queryClient } = start(paths.usage, () =>
      failing ? json({ error: { code: 'internal', message: 'Something broke' } }, 500) : json(me),
    )
    const nav = await screen.findByRole('navigation', { name: 'Main' })

    failing = true
    await queryClient.refetchQueries({ queryKey: sessionQueryKey })
    await waitFor(() => expect(queryClient.getQueryState(sessionQueryKey)?.status).toBe('error'))

    // The same element, so nothing below the layout was mounted again.
    expect(screen.getByRole('navigation', { name: 'Main' })).toBe(nav)
    expect(screen.queryByRole('alert')).toBeNull()
  }, 10_000)

  it('offers a retry when the server fails', async () => {
    start(paths.usage, () => json({ error: { code: 'internal', message: 'Something broke' } }, 500))

    expect((await screen.findByRole('alert', {}, { timeout: 5000 })).textContent).toContain('Something broke')
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy()
  }, 10_000)
})
