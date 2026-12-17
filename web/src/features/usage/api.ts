import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Usage = Schemas['Usage']
export type KeyUsage = Schemas['KeyUsage']
export type Budget = Schemas['Budget']
export type BudgetInput = Schemas['BudgetInput']
export type UsageRange = '24h' | '7d' | '30d'

export interface UsageFilters {
  range: UsageRange
  applicationId?: string
  apiKeyId?: string
}

export function useUsage(filters: UsageFilters, enabled = true) {
  return useQuery({
    queryKey: ['usage', filters.range, filters.applicationId ?? '', filters.apiKeyId ?? ''],
    enabled,
    queryFn: () =>
      unwrap(
        api.GET('/admin/v1/usage', {
          params: {
            query: { range: filters.range, application_id: filters.applicationId, api_key_id: filters.apiKeyId },
          },
        }),
      ),
  })
}

/** Names for the application filter. The page works without them. */
export function useApplicationOptions() {
  return useQuery({
    queryKey: ['usage', 'applications'],
    queryFn: async () =>
      (await unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 200 } } }))).data,
  })
}

/** Every budget, with its settings. The pages are short, so all are read. */
export function useBudgets() {
  return useQuery({
    queryKey: ['budgets'],
    queryFn: async () => {
      const budgets: Budget[] = []
      let cursor: string | undefined
      do {
        const page = await unwrap(api.GET('/admin/v1/budgets', { params: { query: { limit: 200, cursor } } }))
        budgets.push(...page.data)
        cursor = page.next_cursor ?? undefined
      } while (cursor)
      return budgets
    },
  })
}

function useRefreshBudgets() {
  const queryClient = useQueryClient()
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ['budgets'] }),
      queryClient.invalidateQueries({ queryKey: ['usage'] }),
    ])
}

export function useSetBudget(apiKeyId: string) {
  const refresh = useRefreshBudgets()
  return useMutation({
    mutationFn: (body: BudgetInput) =>
      unwrap(
        api.PUT('/admin/v1/budgets/{scope}/{scope_id}', {
          params: { path: { scope: 'api_key', scope_id: apiKeyId } },
          body,
        }),
      ),
    onSuccess: refresh,
  })
}

export function useDeleteBudget(apiKeyId: string) {
  const refresh = useRefreshBudgets()
  return useMutation({
    mutationFn: () =>
      unwrap(api.DELETE('/admin/v1/budgets/{scope}/{scope_id}', { params: { path: { scope: 'api_key', scope_id: apiKeyId } } })),
    onSuccess: refresh,
  })
}
