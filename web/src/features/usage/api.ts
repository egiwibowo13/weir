import { useQuery } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Usage = Schemas['Usage']
export type KeyUsage = Schemas['KeyUsage']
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
