import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, sessionQueryKey, unwrap, type Schemas } from '../../shared/api'

export type Settings = Schemas['Settings']
export type SettingsPatch = Schemas['SettingsPatch']
export type AdminAccount = Schemas['AdminAccount']
export type Invite = Schemas['Invite']

export const queryKeys = {
  settings: ['settings', 'general'] as const,
  admins: ['settings', 'admins'] as const,
}

export function useSettings() {
  return useQuery({
    queryKey: queryKeys.settings,
    queryFn: () => unwrap(api.GET('/admin/v1/settings')),
  })
}

export function useUpdateSettings() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: SettingsPatch) => unwrap(api.PATCH('/admin/v1/settings', { body })),
    onSuccess: (settings) => queryClient.setQueryData(queryKeys.settings, settings),
  })
}

/** Reads every page. The list of admins is short. */
export function useAdmins() {
  return useQuery({
    queryKey: queryKeys.admins,
    queryFn: async () => {
      const items: AdminAccount[] = []
      let cursor: string | undefined
      do {
        const page = await unwrap(api.GET('/admin/v1/admins', { params: { query: { limit: 200, cursor } } }))
        items.push(...page.data)
        cursor = page.next_cursor ?? undefined
      } while (cursor)
      return items
    },
  })
}

export function useInviteAdmin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (email: string) => unwrap(api.POST('/admin/v1/admins/invites', { body: { email } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.admins }),
  })
}

export function useCancelInvite() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      unwrap(api.DELETE('/admin/v1/admins/invites/{id}', { params: { path: { id } } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.admins }),
  })
}

export function useRemoveAdmin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE('/admin/v1/admins/{id}', { params: { path: { id } } })),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.admins }),
  })
}

export function useAcceptInvite(token: string, onSignedIn: () => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['AcceptInviteRequest']) =>
      unwrap(api.POST('/admin/v1/admins/invites/{token}/accept', { params: { path: { token } }, body })),
    // The variables hold the password, so they are not kept.
    gcTime: 0,
    onSuccess(session) {
      queryClient.removeQueries()
      queryClient.setQueryData(sessionQueryKey, session)
      onSignedIn()
    },
  })
}
