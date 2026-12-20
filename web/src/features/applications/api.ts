import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, api, setupProgressQueryKey, unwrap, type Schemas } from '../../shared/api'
import { idOf } from '../../shared/id'
import { formErrors } from './format'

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
  appModels: (applicationId: string) => ['applications', 'models', applicationId] as const,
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

/** The IDs of the models given to an application. The models of its route come on top. */
export function useApplicationModelIds(applicationId: string) {
  return useQuery({
    queryKey: queryKeys.appModels(applicationId),
    queryFn: async () =>
      (await unwrap(api.GET('/admin/v1/applications/{id}/models', { params: { path: { id: applicationId } } })))
        .model_ids,
  })
}

export const useRemoveApplicationModel = (applicationId: string) =>
  useChange((modelId: string) =>
    unwrap(api.DELETE('/admin/v1/applications/{id}/models/{modelId}', { params: { path: { id: applicationId, modelId } } })),
  )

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

/** The latest events of one application, newest first. */
export function useApplicationEvents(applicationId: string, limit = 8) {
  return useQuery({
    queryKey: ['applications', 'events', applicationId, limit],
    queryFn: () =>
      unwrap(api.GET('/admin/v1/events', { params: { query: { application_id: applicationId, limit } } })),
  })
}

export interface ProviderChange {
  /** An existing provider, or a new one made from `kind`. */
  providerId?: string
  kind?: Provider['kind']
  baseUrl?: string
  apiKey?: string
  /** A model that exists already. Then `model` is not needed. */
  modelId?: string
  /** The name of a new model, as the provider calls it. */
  model?: string
  /** A model for the fallback, null for none. Left out, it stays as it is. */
  fallbackId?: string | null
}

/**
 * Points the route of an application at a model of another provider. A new
 * provider and a new model are made when needed. If a step fails, what the
 * earlier steps made is removed again, so nothing is left behind.
 */
export function useChangeProvider(setup: ApplicationSetup, target: 'route' | 'application' = 'route') {
  const queryClient = useQueryClient()
  return useMutation({
    // The input can hold a provider key, so it is not kept.
    gcTime: 0,
    mutationFn: async (change: ProviderChange) => {
      const route = setup.route
      if (target === 'route' && !route) throw new Error('This application has no route')
      const made: (() => Promise<unknown>)[] = []
      const free = async <T,>(base: string, create: (slug: string) => Promise<T>): Promise<T> => {
        for (let attempt = 1; ; attempt += 1) {
          const slug = attempt === 1 ? base : `${base.slice(0, 95)}-${attempt}`
          try {
            return await create(slug)
          } catch (error) {
            if (attempt >= 9 || !(error instanceof ApiError && error.code === 'name_taken') && !formErrorFields(error).slug) throw error
          }
        }
      }
      try {
        const providers = await allPages((cursor) =>
          unwrap(api.GET('/admin/v1/providers', { params: { query: { limit: 200, cursor } } })),
        )
        let provider = providers.find((item) => item.id === change.providerId)
        let providerId = change.providerId
        if (!providerId) {
          const other = providers.find((item) => item.kind === change.kind)
          const posture = other && {
            location: other.posture.location,
            zero_retention: other.posture.zero_retention,
            training_use: other.posture.training_use,
            source_url: other.posture.source_url,
          }
          provider = await free(idOf(`${setup.application.name}-${change.kind}`), (slug) =>
            unwrap(
              api.POST('/admin/v1/providers', {
                body: {
                  slug,
                  kind: change.kind!,
                  base_url: change.baseUrl || null,
                  api_key: change.apiKey || null,
                  ...(posture && { posture }),
                },
              }),
            ),
          )
          const id = provider.id
          made.push(() => unwrap(api.DELETE('/admin/v1/providers/{id}', { params: { path: { id } } })))
          providerId = id
        }

        const models = await allPages((cursor) =>
          unwrap(api.GET('/admin/v1/models', { params: { query: { limit: 200, cursor } } })),
        )
        let model = change.modelId
          ? models.find((item) => item.id === change.modelId)
          : models.find((item) => item.provider_id === providerId && item.provider_model === change.model)
        if (!model && !change.model) throw new Error('Choose a model')
        if (!model) {
          model = await free(idOf(`${provider?.slug ?? 'model'}-${change.model}`), (slug) =>
            unwrap(
              api.POST('/admin/v1/models', {
                body: {
                  slug,
                  provider_id: providerId!,
                  provider_model: change.model!,
                  display_name: change.model!,
                  max_class: setup.primary_model?.max_class ?? 'internal',
                },
              }),
            ),
          )
          const id = model.id
          made.push(() => unwrap(api.DELETE('/admin/v1/models/{id}', { params: { path: { id } } })))
        }

        if (target === 'application') {
          // The application may use the model, next to the ones it has.
          return await unwrap(
            api.PUT('/admin/v1/applications/{id}/models/{modelId}', {
              params: { path: { id: setup.application.id, modelId: model.id } },
            }),
          )
        }
        return await unwrap(
          api.PATCH('/admin/v1/routes/{id}', {
            params: { path: { id: route!.id } },
            body: {
              primary_model_id: model.id,
              ...(change.fallbackId !== undefined && { fallback_model_id: change.fallbackId }),
            },
          }),
        )
      } catch (error) {
        // Newest first, because a model needs its provider.
        for (const undo of made.reverse()) await undo().catch(() => undefined)
        throw error
      }
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.all })
      void queryClient.invalidateQueries({ queryKey: ['catalog'] })
    },
  })
}

function formErrorFields(error: unknown): Record<string, string> {
  return formErrors(error).fields
}
