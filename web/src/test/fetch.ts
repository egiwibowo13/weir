import { vi } from 'vitest'

export function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

/** Replaces fetch for one test. The handler sees every request. */
export function stubFetch(handler: (request: Request) => Response | Promise<Response>) {
  const fetch = vi.fn(async (request: Request) => handler(request))
  vi.stubGlobal('fetch', fetch)
  return fetch
}
