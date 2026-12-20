import { MutationCache, QueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { ApiError, errorMessage } from './client'

export function createQueryClient() {
  return new QueryClient({
    // A failed change always tells the person, even when the form shows no field for it.
    // Field errors on a form are shown beside the fields, so they are not repeated.
    mutationCache: new MutationCache({
      onError: (error) => {
        if (error instanceof ApiError && error.status === 401) return
        if (error instanceof ApiError && Object.keys(error.fields).length > 0) return
        toast.error(errorMessage(error))
      },
    }),
    defaultOptions: {
      queries: {
        // An error the server answered on purpose does not change on retry.
        retry: (failures, error) => !(error instanceof ApiError && error.status < 500) && failures < 1,
      },
    },
  })
}
