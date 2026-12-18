import { useQuery } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from './client'

export const setupProgressQueryKey = ['setup-progress'] as const

export interface SetupProgress {
  /** Any provider exists. */
  hasProvider: boolean
  /** An enabled model and an enabled route exist. */
  hasRoute: boolean
  /** Any application exists. */
  hasApplication: boolean
  /** The first provider, so the wizard can pick up where it stopped. */
  provider: Schemas['Provider'] | null
  /** Every part of setup is done. */
  complete: boolean
}

/**
 * What the admin has set up so far. Only runs while signed in.
 * An unexpected answer counts as "unknown", so no prompt shows on a guess.
 */
export function useSetupProgress(enabled = true) {
  return useQuery({
    queryKey: setupProgressQueryKey,
    enabled,
    retry: false,
    staleTime: 15_000,
    // The wizard must decide from fresh answers.
    refetchOnMount: 'always',
    async queryFn(): Promise<SetupProgress> {
      const [providers, models, routes, applications] = await Promise.all([
        unwrap(api.GET('/admin/v1/providers', { params: { query: { limit: 1 } } })),
        unwrap(api.GET('/admin/v1/models', { params: { query: { limit: 50 } } })),
        unwrap(api.GET('/admin/v1/routes', { params: { query: { limit: 50 } } })),
        unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 1 } } })),
      ])
      if (![providers, models, routes, applications].every((page) => Array.isArray(page.data))) {
        throw new Error('Unexpected answer')
      }
      const hasProvider = providers.data.length > 0
      const hasRoute = models.data.some((item) => item.enabled) && routes.data.some((item) => item.enabled)
      const hasApplication = applications.data.length > 0
      return {
        hasProvider,
        hasRoute,
        hasApplication,
        provider: providers.data[0] ?? null,
        complete: hasProvider && hasRoute && hasApplication,
      }
    },
  })
}
