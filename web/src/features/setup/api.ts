import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, sessionQueryKey, setupProgressQueryKey, setupStatusQueryKey, unwrap, type Schemas } from '../../shared/api'

export type ProviderKind = Schemas['NewProvider']['kind']
export type Mode = Schemas['Application']['mode']
export type Connection = Schemas['Connection']

export function useCreateAdmin(onCreated: () => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['SetupRequest']) => unwrap(api.POST('/admin/v1/setup', { body })),
    // The variables hold the password and the setup token, so they are not kept.
    gcTime: 0,
    onSuccess(session) {
      queryClient.setQueryData(sessionQueryKey, session)
      queryClient.setQueryData(setupStatusQueryKey, { needs_setup: false })
      onCreated()
    },
  })
}

export interface ConnectInput {
  applicationName: string
  model: string
  mode: Mode
  /** Set to use a provider that exists. Its credentials are kept as they are. */
  providerId?: string
  kind: ProviderKind
  apiKey?: string
  baseUrl?: string
}

/**
 * Creates the application, its route and its first key in one call, with a new
 * provider or an existing one. The server removes what it made if a step fails,
 * and a repeated call does not create the application twice.
 */
export function useConnect(onConnected: (connection: Connection) => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ applicationName, model, mode, providerId, kind, apiKey, baseUrl }: ConnectInput) =>
      unwrap(
        api.POST('/admin/v1/connections', {
          body: {
            application_name: applicationName,
            model,
            mode,
            ...(providerId
              ? { provider_id: providerId }
              : { provider_kind: kind, ...(apiKey && { api_key: apiKey }), ...(baseUrl && { base_url: baseUrl }) }),
          },
        }),
      ),
    // The answer holds the only copy of the key, so it is dropped with the page.
    gcTime: 0,
    onSuccess(connection) {
      // The dashboard banner reads this, so it must not show old answers.
      void queryClient.invalidateQueries({ queryKey: setupProgressQueryKey })
      onConnected(connection)
    },
  })
}

/** Looks every 3 seconds until the application has sent its first request. */
export function useFirstRequest(applicationId: string) {
  return useQuery({
    queryKey: ['setup', 'first-request', applicationId],
    async queryFn() {
      const page = await unwrap(
        api.GET('/admin/v1/events', { params: { query: { application_id: applicationId, limit: 20 } } }),
      )
      return page.data.find((event) => event.kind === 'request') ?? null
    },
    refetchInterval: (query) => (query.state.data ? false : 3000),
    retry: false,
  })
}
