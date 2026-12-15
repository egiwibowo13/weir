import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from '../../shared/api'

export type Overview = Schemas['Overview']
export type Range = '24h' | '7d' | '30d'

export function useOverview(range: Range) {
  return useQuery({
    queryKey: ['overview', range],
    queryFn: () => unwrap(api.GET('/admin/v1/overview', { params: { query: { range } } })),
    // The old numbers stay while another range loads.
    placeholderData: keepPreviousData,
    // Looks for the first request while there is none.
    refetchInterval: (query) => (query.state.data?.has_requests === false ? 3000 : false),
  })
}

/** For the get started list. One application is enough to tell and to name. */
export function useFirstApplication(enabled: boolean) {
  return useQuery({
    queryKey: ['overview', 'first application'],
    queryFn: async () => {
      const page = await unwrap(api.GET('/admin/v1/applications', { params: { query: { limit: 1 } } }))
      return page.data[0] ?? null
    },
    enabled,
  })
}
