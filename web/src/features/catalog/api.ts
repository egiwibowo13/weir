import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Provider = Schemas['Provider']
export type ProviderKind = Provider['kind']
export type NewProvider = Schemas['NewProvider']
export type ProviderPatch = Schemas['ProviderPatch']
export type Model = Schemas['Model']
export type NewModel = Schemas['NewModel']
export type ModelPatch = Schemas['ModelPatch']
export type Route = Schemas['Route']
export type NewRoute = Schemas['NewRoute']
export type RoutePatch = Schemas['RoutePatch']

const all = ['catalog'] as const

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

export function useProviders() {
  return useQuery({
    queryKey: [...all, 'providers'],
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/providers', { params: { query: { limit: 200, cursor } } }))),
    // The health check runs on the server every 30 seconds.
    refetchInterval: 30_000,
  })
}

export function useModels() {
  return useQuery({
    queryKey: [...all, 'models'],
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/models', { params: { query: { limit: 200, cursor } } }))),
  })
}

export function useRoutes() {
  return useQuery({
    queryKey: [...all, 'routes'],
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/routes', { params: { query: { limit: 200, cursor } } }))),
  })
}

/** A change to the catalog, after which every list is read again. */
function useChange<Input, Result>(change: (input: Input) => Promise<Result>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: change,
    // Inputs can hold a provider key, so they are not kept.
    gcTime: 0,
    // Not returned, so that a dialog closes before the lists change under it.
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: all })
    },
  })
}

export const useCreateProvider = () =>
  useChange((body: NewProvider) => unwrap(api.POST('/admin/v1/providers', { body })))

export const useUpdateProvider = (id: string) =>
  useChange((body: ProviderPatch) => unwrap(api.PATCH('/admin/v1/providers/{id}', { params: { path: { id } }, body })))

export const useDeleteProvider = (id: string) =>
  useChange(() => unwrap(api.DELETE('/admin/v1/providers/{id}', { params: { path: { id } } })))

export function useTestProvider() {
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST('/admin/v1/providers/{id}/test', { params: { path: { id } } })),
  })
}

export const useCreateModel = () => useChange((body: NewModel) => unwrap(api.POST('/admin/v1/models', { body })))

export const useUpdateModel = (id: string) =>
  useChange((body: ModelPatch) => unwrap(api.PATCH('/admin/v1/models/{id}', { params: { path: { id } }, body })))

export const useDeleteModel = (id: string) =>
  useChange(() => unwrap(api.DELETE('/admin/v1/models/{id}', { params: { path: { id } } })))

export const useCreateRoute = () => useChange((body: NewRoute) => unwrap(api.POST('/admin/v1/routes', { body })))

export const useUpdateRoute = (id: string) =>
  useChange((body: RoutePatch) => unwrap(api.PATCH('/admin/v1/routes/{id}', { params: { path: { id } }, body })))

export const useDeleteRoute = (id: string) =>
  useChange(() => unwrap(api.DELETE('/admin/v1/routes/{id}', { params: { path: { id } } })))
