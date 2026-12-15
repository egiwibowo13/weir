import createClient, { type Middleware } from 'openapi-fetch'
import type { components, paths as apiPaths } from '../../api/schema'

export type Schemas = components['schemas']

/** An error answer of the admin API (plan 7.4). */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** Message per field, for validation errors. */
  readonly fields: Record<string, string>

  constructor(status: number, code: string, message: string, fields: Record<string, string> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fields = fields
  }
}

/** Text of a failed call, for people. */
export function errorMessage(error: unknown): string {
  // Other errors are network or code errors, whose text is not written for people.
  return error instanceof ApiError ? error.message : 'Weir could not be reached. Check your connection'
}

interface SessionHandlers {
  /** The session is missing or expired. */
  onUnauthorized: () => void
  /** The CSRF token no longer matches the session. */
  onStaleToken: () => void
}

let handlers: SessionHandlers = { onUnauthorized: () => {}, onStaleToken: () => {} }
// Kept in memory only. It comes back with GET /auth/me after a reload.
let csrfToken: string | null = null

export function setSessionHandlers(next: SessionHandlers) {
  handlers = next
}

const safeMethods = new Set(['GET', 'HEAD', 'OPTIONS'])

/** Operations that answer with a Session, and so with the CSRF token. */
const sessionPaths = new Set([
  '/admin/v1/auth/me',
  '/admin/v1/auth/login',
  '/admin/v1/setup',
  '/admin/v1/admins/invites/{token}/accept',
])

async function errorCode(response: Response): Promise<string | undefined> {
  try {
    const body = (await response.clone().json()) as { error?: { code?: string } }
    return body.error?.code
  } catch {
    return undefined
  }
}

const session: Middleware = {
  onRequest({ request }) {
    if (csrfToken && !safeMethods.has(request.method)) {
      request.headers.set('X-CSRF-Token', csrfToken)
    }
    return request
  },
  async onResponse({ response, schemaPath }) {
    if (response.ok) {
      if (sessionPaths.has(schemaPath)) {
        const body = (await response.clone().json()) as Schemas['Session']
        csrfToken = body.csrf_token
      } else if (schemaPath === '/admin/v1/auth/logout') {
        csrfToken = null
      }
    } else if (response.status === 401) {
      // A wrong password is also a 401, with another code.
      if ((await errorCode(response)) === 'unauthorized') {
        csrfToken = null
        handlers.onUnauthorized()
      }
    } else if (response.status === 403 && (await errorCode(response)) === 'invalid_csrf_token') {
      handlers.onStaleToken()
    }
    return response
  },
}

/** Typed client of api/openapi.yaml. Use it with `unwrap`. */
export const api = createClient<apiPaths>({
  baseUrl: window.location.origin,
  // Looked up per call, so tests can replace fetch.
  fetch: (request) => globalThis.fetch(request),
})
api.use(session)

interface Result<T> {
  data?: T
  error?: unknown
  response: Response
}

/**
 * Returns the body of a call and throws ApiError for an error answer, which is
 * what TanStack Query expects.
 */
export async function unwrap<T>(call: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await call
  if (!response.ok) {
    const detail = (error as Partial<Schemas['Error']> | undefined)?.error
    throw new ApiError(
      response.status,
      detail?.code ?? 'request_failed',
      detail?.message ?? 'Something went wrong. Try again',
      detail?.fields,
    )
  }
  return data as T
}
