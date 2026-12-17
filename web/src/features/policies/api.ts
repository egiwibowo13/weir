import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type PolicySet = Schemas['PolicySet']
export type PolicyProblem = Schemas['PolicyProblem']
export type Detector = Schemas['Detector']

export const queryKeys = {
  set: ['policies', 'set'] as const,
  validate: (yaml: string) => ['policies', 'validate', yaml] as const,
  detectors: ['policies', 'detectors'] as const,
  routes: ['policies', 'routes'] as const,
  providers: ['policies', 'providers'] as const,
  applications: ['policies', 'applications'] as const,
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

export function usePolicySet() {
  return useQuery({
    queryKey: queryKeys.set,
    queryFn: () => unwrap(api.GET('/admin/v1/policy-sets/default')),
  })
}

export function useSaveDraft() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (sourceYaml: string) =>
      unwrap(api.PUT('/admin/v1/policy-sets/default/draft', { body: { source_yaml: sourceYaml } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.set }),
  })
}

/** Problems of a YAML text, as the server sees them. Waits while `yaml` is null. */
export function useValidation(yaml: string | null) {
  return useQuery({
    queryKey: queryKeys.validate(yaml ?? ''),
    enabled: yaml !== null,
    queryFn: () => unwrap(api.POST('/admin/v1/policy-sets/default/draft/validate', { body: { source_yaml: yaml ?? '' } })),
    staleTime: Infinity,
    retry: false,
  })
}

/** Lists for the rule form. The page works without them. */
export function useDetectors() {
  return useQuery({
    queryKey: queryKeys.detectors,
    queryFn: async () => (await unwrap(api.GET('/admin/v1/detectors'))).data,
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

export function useApplications() {
  return useQuery({
    queryKey: queryKeys.applications,
    queryFn: () =>
      allPages((cursor) => unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 200, cursor } } }))),
  })
}

export type SimulateResult = Schemas['SimulateResult']
export type ImpactResult = Schemas['ImpactResult']

/** Tests a sample text. The text is sent once and never kept. */
export function useSimulate() {
  return useMutation({
    mutationFn: (body: { application_id: string; text: string }) =>
      unwrap(api.POST('/admin/v1/simulate', { body })),
  })
}

/** Counts how the saved draft changes the decisions of the last 24 hours. */
export function useImpact() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/admin/v1/policy-sets/default/draft/impact')),
  })
}

export type PolicyVersion = Schemas['PolicyVersion']
export type PolicyVersionDetail = Schemas['PolicyVersionDetail']

const versionKeys = {
  list: ['policies', 'versions'] as const,
  one: (version: number | null) => ['policies', 'versions', version] as const,
}

/** The history of the default set, newest first. */
export function useVersions() {
  return useQuery({
    queryKey: versionKeys.list,
    queryFn: () => allPages((cursor) => unwrap(api.GET('/admin/v1/policy-sets/default/versions', { params: { query: { limit: 200, cursor } } }))),
  })
}

/** One version with its text. Waits while `version` is null. */
export function useVersion(version: number | null) {
  return useQuery({
    queryKey: versionKeys.one(version),
    enabled: version !== null,
    queryFn: () => unwrap(api.GET('/admin/v1/policy-sets/default/versions/{v}', { params: { path: { v: version ?? 0 } } })),
    staleTime: Infinity,
  })
}

function useRefreshAfter() {
  const queryClient = useQueryClient()
  return () => Promise.all([
    queryClient.invalidateQueries({ queryKey: queryKeys.set }),
    queryClient.invalidateQueries({ queryKey: versionKeys.list }),
  ])
}

export function usePublish() {
  const refresh = useRefreshAfter()
  return useMutation({
    mutationFn: (note: string) => unwrap(api.POST('/admin/v1/policy-sets/default/publish', { body: { note } })),
    onSuccess: refresh,
  })
}

export function useRollback() {
  const refresh = useRefreshAfter()
  return useMutation({
    mutationFn: (version: number) => unwrap(api.POST('/admin/v1/policy-sets/default/rollback', { body: { version } })),
    onSuccess: refresh,
  })
}
