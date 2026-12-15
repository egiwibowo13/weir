import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, sessionQueryKey, unwrap, type Schemas } from '../../shared/api'

export function useLogin(onSignedIn: () => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: Schemas['LoginRequest']) => unwrap(api.POST('/admin/v1/auth/login', { body })),
    // The variables hold the password, so they are not kept.
    gcTime: 0,
    onSuccess(session) {
      // Nothing of an earlier session may show up for this admin.
      queryClient.removeQueries()
      queryClient.setQueryData(sessionQueryKey, session)
      onSignedIn()
    },
  })
}
