import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, setupProgressQueryKey, unwrap, type Schemas } from '../../shared/api'

export type Application = Schemas['Application']
export type ApiKey = Schemas['APIKey']
export type CreatedApiKey = Schemas['CreatedAPIKey']
export type ApplicationPatch = Schemas['ApplicationPatch']
export type NewApiKey = Schemas['NewAPIKey']
export type Route = Schemas['Route']
export type Provider = Schemas['Provider']
export type Connection = Schemas['Connection']
export type ConnectRequest = Schemas['ConnectRequest']
export type ApplicationSetup = Schemas['ApplicationSetup']
export type Model = Schemas['Model']
export type RoutePatch = Schemas['RoutePatch']
export type ModelPatch = Schemas['ModelPatch']
export type ProviderPatch = Schemas['ProviderPatch']

export const queryKeys = {
  all: ['applications'] as const,
  list: ['applications', 'list'] as const,
  setup: (applicationId: string) => ['applications', 'setup', applicationId] as const,
  models: ['applications', 'models'] as const,
  keys: (applicationId: string) => ['applications', 'keys', applicationId] as const,
  usage: ['applications', 'usage', '24h'] as const,
  routes: ['applications', 'routes'] as const,
  providers: ['applications', 'providers'] as const,
}

interface Page<T> {
  data: T[]
  next_cursor: string | null
}

/** Reads every page of a list. These lists are short. */
async function allPages<T>(load: (cursor: string | undefined) => Promise<Page<T>>): Promise<T[]> {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const page = await load(cursor)
    items.push(...page.data)
    cursor = page.next_cursor ?? undefined
  } while (cursor)
  return items
}

export function useApplications() {
  return useQuery({
    queryKey: queryKeys.list,
    queryFn: () =>
      allPages((cursor) =>
        unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 200, cursor } } })),
      ),
  })
}

export function useKeys(applicationId: string) {
  return useQuery({
    queryKey: queryKeys.keys(applicationId),
    queryFn: () =>
      allPages((cursor) =>
        unwrap(
          api.GET('/admin/v1/applications/{id}/keys', {
            params: { path: { id: applicationId }, query: { limit: 200, cursor } },
          }),
        ),
      ),
  })
}

export function useRoutes() {
  return useQuery({
    queryKey: queryKeys.routes,
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/routes', { params: { query: { limit: 200, cursor } } }))),
  })
}

export function useProviders() {
  return useQuery({
    queryKey: queryKeys.providers,
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/providers', { params: { query: { limit: 200, cursor } } }))),
  })
}

export function useModels() {
  return useQuery({
    queryKey: queryKeys.models,
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/models', { params: { query: { limit: 200, cursor } } }))),
  })
}

/** Everything the detail page shows, in one call. */
export function useApplicationSetup(applicationId: string) {
  return useQuery({
    queryKey: queryKeys.setup(applicationId),
    queryFn: () => unwrap(api.GET('/admin/v1/applications/{id}/setup', { params: { path: { id: applicationId } } })),
  })
}

/** A change to the setup, after which the detail and the lists are read again. */
function useChange<Input, Result>(change: (input: Input) => Promise<Result>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: change,
    // Inputs can hold a provider key, so they are not kept.
    gcTime: 0,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.all })
      // The catalog pages read the same routes, models and providers.
      void queryClient.invalidateQueries({ queryKey: ['catalog'] })
    },
  })
}

export const useUpdateRoute = (id: string) =>
  useChange((body: RoutePatch) => unwrap(api.PATCH('/admin/v1/routes/{id}', { params: { path: { id } }, body })))

export const useUpdateModel = (id: string) =>
  useChange((body: ModelPatch) => unwrap(api.PATCH('/admin/v1/models/{id}', { params: { path: { id } }, body })))

export const useUpdateProvider = (id: string) =>
  useChange((body: ProviderPatch) => unwrap(api.PATCH('/admin/v1/providers/{id}', { params: { path: { id } }, body })))

export const useOwnRoute = (applicationId: string) =>
  useChange(() => unwrap(api.POST('/admin/v1/applications/{id}/own-route', { params: { path: { id: applicationId } } })))

export const useOwnProvider = (applicationId: string) =>
  useChange(() =>
    unwrap(api.POST('/admin/v1/applications/{id}/own-provider', { params: { path: { id: applicationId } } })),
  )

/** Request counts of the last 24 hours. The page works without them. */
export function useUsage() {
  return useQuery({
    queryKey: queryKeys.usage,
    queryFn: () => unwrap(api.GET('/admin/v1/usage', { params: { query: { range: '24h' } } })),
  })
}

/**
 * Creates the application with its route and first key on a provider that exists.
 * The answer holds the key, so it is dropped as soon as the dialog closes.
 */
export function useConnectApplication() {
  const queryClient = useQueryClient()
  return useMutation({
    gcTime: 0,
    mutationFn: (body: ConnectRequest) => unwrap(api.POST('/admin/v1/connections', { body })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.list })
      void queryClient.invalidateQueries({ queryKey: queryKeys.routes })
      void queryClient.invalidateQueries({ queryKey: setupProgressQueryKey })
    },
  })
}

export function useUpdateApplication(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: ApplicationPatch) =>
      unwrap(api.PATCH('/admin/v1/applications/{id}', { params: { path: { id } }, body })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.setup(id) })
      return queryClient.invalidateQueries({ queryKey: queryKeys.list })
    },
  })
}

export function useDeleteApplication(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => unwrap(api.DELETE('/admin/v1/applications/{id}', { params: { path: { id } } })),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: queryKeys.keys(id) })
      queryClient.removeQueries({ queryKey: queryKeys.setup(id) })
      return queryClient.invalidateQueries({ queryKey: queryKeys.list })
    },
  })
}

export function useCreateKey(applicationId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    // The answer holds the key. It is dropped as soon as the dialog closes.
    gcTime: 0,
    mutationFn: (body: NewApiKey) =>
      unwrap(api.POST('/admin/v1/applications/{id}/keys', { params: { path: { id: applicationId } }, body })),
    // Not returned, so that the key shows without waiting for the lists.
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.list })
      void queryClient.invalidateQueries({ queryKey: queryKeys.keys(applicationId) })
    },
  })
}

export function useRevokeKey(applicationId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (keyId: string) => unwrap(api.POST('/admin/v1/keys/{id}/revoke', { params: { path: { id: keyId } } })),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.list }),
        queryClient.invalidateQueries({ queryKey: queryKeys.keys(applicationId) }),
      ]),
  })
}
