import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, sessionQueryKey, setupStatusQueryKey, unwrap, type Schemas } from '../../shared/api'

export type ProviderKind = Schemas['NewProvider']['kind']
export type Mode = Schemas['Application']['mode']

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

export interface ProviderInput {
  /** Set when the wizard already created this provider. */
  id?: string
  kind: ProviderKind
  apiKey?: string
  baseUrl?: string
}

export function useConnectProvider(onConnected: (provider: Schemas['Provider']) => void) {
  return useMutation({
    mutationFn({ id, kind, apiKey, baseUrl }: ProviderInput) {
      const credentials = { ...(apiKey && { api_key: apiKey }), ...(baseUrl && { base_url: baseUrl }) }
      return id
        ? unwrap(api.PATCH('/admin/v1/providers/{id}', { params: { path: { id } }, body: credentials }))
        : unwrap(api.POST('/admin/v1/providers', { body: { slug: kind, kind, ...credentials } }))
    },
    gcTime: 0,
    onSuccess: onConnected,
  })
}

export interface ApplicationInput {
  name: string
  mode: Mode
}

/** What the wizard has created so far. */
export interface CreatedApplication extends ApplicationInput {
  id: string
  /** The full API key. The server returns it only once. */
  key?: string
}

/**
 * Creates the application and its first key. `onSaved` also runs when only the
 * application was saved, so that a retry does not create it twice.
 */
export function useCreateApplication(
  current: CreatedApplication | null,
  onSaved: (application: CreatedApplication) => void,
  onReady: () => void,
) {
  return useMutation({
    async mutationFn(input: ApplicationInput) {
      const saved = current
        ? await unwrap(
            api.PATCH('/admin/v1/applications/{id}', { params: { path: { id: current.id } }, body: input }),
          )
        : await unwrap(api.POST('/admin/v1/applications', { body: input }))
      const application: CreatedApplication = { id: saved.id, name: saved.name, mode: saved.mode, key: current?.key }
      onSaved(application)
      if (application.key) return
      const created = await unwrap(
        api.POST('/admin/v1/applications/{id}/keys', {
          params: { path: { id: saved.id } },
          body: { name: 'Setup key', kind: 'test' },
        }),
      )
      onSaved({ ...application, key: created.key })
    },
    gcTime: 0,
    onSuccess: onReady,
  })
}

/** The model name for the sample request: a route, else a model, else nothing. */
export function useSampleModel() {
  return useQuery({
    queryKey: ['setup', 'sample-model'],
    async queryFn() {
      const routes = await unwrap(api.GET('/admin/v1/routes'))
      const route = routes.data.find((item) => item.enabled)
      if (route) return route.name
      const models = await unwrap(api.GET('/admin/v1/models'))
      return models.data.find((item) => item.enabled)?.slug ?? null
    },
    retry: false,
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
