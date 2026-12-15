import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { describe, expect, it } from 'vitest'
import { createQueryClient, sessionQueryKey } from '../../shared/api'
import { paths } from '../../shared/paths'
import { json, stubFetch } from '../../test/fetch'
import { routes } from './routes'

const me = { id: 'a', email: 'a@b.co', name: 'A', is_owner: true, csrf_token: 't' }

function start(login: () => Response, needsSetup = false) {
  stubFetch((request) => (request.url.endsWith('/auth/login') ? login() : json({ needs_setup: needsSetup })))
  const queryClient = createQueryClient()
  const router = createMemoryRouter([...routes, { path: paths.overview, element: <p>Overview page</p> }], {
    initialEntries: [paths.signIn],
  })
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { router, queryClient }
}

async function signIn() {
  await userEvent.type(screen.getByLabelText('Email'), 'a@b.co')
  await userEvent.type(screen.getByLabelText('Password'), 'correct horse battery')
  await userEvent.click(screen.getByRole('button', { name: 'Sign in' }))
}

describe('LoginPage', () => {
  it('signs in and opens the dashboard', async () => {
    const { router, queryClient } = start(() => json(me))

    await signIn()

    await waitFor(() => expect(router.state.location.pathname).toBe(paths.overview))
    expect(queryClient.getQueryData(sessionQueryKey)).toEqual(me)
  })

  it('shows why sign in failed', async () => {
    const { router } = start(() => json({ error: { code: 'invalid_credentials', message: 'Wrong email or password' } }, 401))

    await signIn()

    expect((await screen.findByRole('alert')).textContent).toBe('Wrong email or password')
    expect(router.state.location.pathname).toBe(paths.signIn)
  })

  it('offers setup only while there is no admin', async () => {
    start(() => json(me), true)

    expect(await screen.findByRole('link', { name: 'Set up Weir' })).toBeTruthy()
  })
})
