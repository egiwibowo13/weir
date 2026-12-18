import { useQuery } from '@tanstack/react-query'
import { api, unwrap } from './client'

/** Write the answer of sign in or setup here, so no extra request is needed. */
export const sessionQueryKey = ['session'] as const

export function useSession({ enabled = true }: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: sessionQueryKey,
    queryFn: () => unwrap(api.GET('/admin/v1/auth/me')),
    staleTime: 60_000,
    enabled,
  })
}

export const setupStatusQueryKey = ['setup-status'] as const

/** Whether the first admin is still missing. */
export function useSetupStatus() {
  return useQuery({
    queryKey: setupStatusQueryKey,
    queryFn: () => unwrap(api.GET('/admin/v1/setup/status')),
  })
}

export type GatewayHealth = 'checking' | 'healthy' | 'unreachable'

/** Whether the server and its database answer. */
export function useGatewayHealth(): GatewayHealth {
  const status = useQuery({
    queryKey: ['gateway-health'],
    queryFn: () => unwrap(api.GET('/admin/v1/setup/status')),
    refetchInterval: 30_000,
    retry: false,
  })
  if (status.isError) return 'unreachable'
  return status.isSuccess ? 'healthy' : 'checking'
}
