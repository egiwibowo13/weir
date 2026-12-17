import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, unwrap, type Schemas } from './client'

export type Alert = Schemas['Alert']

export const openAlertsQueryKey = ['alerts', 'open'] as const

/** Alerts that still need attention. Checked again every 30 seconds. */
export function useOpenAlerts() {
  return useQuery({
    queryKey: openAlertsQueryKey,
    queryFn: () => unwrap(api.GET('/admin/v1/alerts', { params: { query: { open: true, limit: 200 } } })),
    refetchInterval: 30_000,
  })
}

export function useResolveAlert() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST('/admin/v1/alerts/{id}/resolve', { params: { path: { id } } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: openAlertsQueryKey }),
  })
}
