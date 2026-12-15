import { beforeEach, describe, expect, it, vi } from 'vitest'
import { json, stubFetch } from '../../test/fetch'
import { ApiError, api, setSessionHandlers, unwrap } from './client'

const me = { id: 'a', email: 'a@b.co', name: 'A', is_owner: true, csrf_token: 'token1' }
const onUnauthorized = vi.fn()
const onStaleToken = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  setSessionHandlers({ onUnauthorized, onStaleToken })
})

describe('api client', () => {
  it('sends the CSRF token of the session with unsafe methods only', async () => {
    const seen: [string, string | null][] = []
    stubFetch((request) => {
      seen.push([request.method, request.headers.get('X-CSRF-Token')])
      return request.url.endsWith('/logout') ? new Response(null, { status: 204 }) : json(me)
    })

    await unwrap(api.GET('/admin/v1/auth/me'))
    await unwrap(api.GET('/admin/v1/auth/me'))
    await unwrap(api.POST('/admin/v1/auth/logout'))
    // Signing out forgets the token.
    await unwrap(api.POST('/admin/v1/auth/logout'))

    expect(seen).toEqual([
      ['GET', null],
      ['GET', null],
      ['POST', 'token1'],
      ['POST', null],
    ])
  })

  it('reports a lost session and throws the API error', async () => {
    stubFetch(() => json({ error: { code: 'unauthorized', message: 'Sign in to continue' } }, 401))

    const call = unwrap(api.GET('/admin/v1/auth/me'))

    await expect(call).rejects.toMatchObject({ status: 401, code: 'unauthorized', message: 'Sign in to continue' })
    await expect(call).rejects.toBeInstanceOf(ApiError)
    expect(onUnauthorized).toHaveBeenCalledOnce()
  })

  it('does not treat a wrong password as a lost session', async () => {
    stubFetch(() => json({ error: { code: 'invalid_credentials', message: 'Wrong email or password' } }, 401))

    const call = unwrap(api.POST('/admin/v1/auth/login', { body: { email: 'a@b.co', password: 'x' } }))

    await expect(call).rejects.toMatchObject({ code: 'invalid_credentials' })
    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  it('asks for a new token when the CSRF token is stale', async () => {
    stubFetch(() => json({ error: { code: 'invalid_csrf_token', message: 'Reload the page and try again' } }, 403))

    await expect(unwrap(api.POST('/admin/v1/auth/logout'))).rejects.toMatchObject({ status: 403 })
    expect(onStaleToken).toHaveBeenCalledOnce()
  })

  it('keeps field errors and copes with an answer that is not JSON', async () => {
    stubFetch(() => json({ error: { code: 'validation_failed', message: 'Check the fields', fields: { email: 'Required' } } }, 400))
    await expect(unwrap(api.GET('/admin/v1/auth/me'))).rejects.toMatchObject({ fields: { email: 'Required' } })

    stubFetch(() => new Response('<html>', { status: 502 }))
    await expect(unwrap(api.GET('/admin/v1/auth/me'))).rejects.toMatchObject({ status: 502, code: 'request_failed' })
  })
})
